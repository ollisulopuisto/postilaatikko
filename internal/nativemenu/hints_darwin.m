//go:build darwin && cgo

#import <Cocoa/Cocoa.h>
#import <objc/message.h>
#import <objc/runtime.h>

static char shortcutHintsKey;
static char shortcutBaseClassKey;
static char shortcutLookupKey;

// Native equivalents supply AppKit's shortcut column, but the webview still
// owns these bindings. Hide only hints during native keyboard lookup, restoring
// them synchronously before drawing resumes. Clipboard and role shortcuts stay.
static BOOL performHintKeyEquivalent(NSMenu *menu, SEL selector, NSEvent *event) {
    struct objc_super parent = {menu, (Class)objc_getAssociatedObject(menu, &shortcutBaseClassKey)};
    if ([objc_getAssociatedObject(menu, &shortcutLookupKey) boolValue]) {
        return ((BOOL (*)(struct objc_super *, SEL, NSEvent *))objc_msgSendSuper)(&parent, selector, event);
    }
    objc_setAssociatedObject(menu, &shortcutLookupKey, @YES, OBJC_ASSOCIATION_RETAIN_NONATOMIC);
    NSArray *hints = [objc_getAssociatedObject(menu, &shortcutHintsKey) retain];
    NSMutableArray *previous = [NSMutableArray array];
    for (NSDictionary *hint in hints) {
        NSMenuItem *item = hint[@"item"];
        [previous addObject:@{@"item":item, @"key":item.keyEquivalent, @"modifiers":@(item.keyEquivalentModifierMask)}];
        item.keyEquivalent = @"";
    }
    @try {
        return ((BOOL (*)(struct objc_super *, SEL, NSEvent *))objc_msgSendSuper)(&parent, selector, event);
    } @finally {
        for (NSDictionary *hint in previous) {
            NSMenuItem *item = hint[@"item"];
            item.keyEquivalent = hint[@"key"];
            item.keyEquivalentModifierMask = [hint[@"modifiers"] unsignedIntegerValue];
        }
        [hints release];
        objc_setAssociatedObject(menu, &shortcutLookupKey, nil, OBJC_ASSOCIATION_ASSIGN);
    }
}

static void decorateMenu(NSMenu *menu, NSArray *definitions);

static void applyHints(NSMenu *menu, NSArray *definitions, NSMutableArray *hints) {
    for (NSDictionary *definition in definitions) {
        NSMenuItem *item = nil;
        for (NSMenuItem *candidate in menu.itemArray) {
            if (![candidate.title isEqualToString:definition[@"title"]]) continue;
            if (item) { item = nil; break; } // Ambiguous labels fail closed.
            item = candidate;
        }
        if (!item) continue;
        if (item.submenu) {
            decorateMenu(item.submenu, definition[@"children"]);
            [hints addObjectsFromArray:objc_getAssociatedObject(item.submenu, &shortcutHintsKey) ?: @[]];
        }
        NSString *key = definition[@"key"];
        if (!key.length) continue;
        item.keyEquivalent = key;
        item.keyEquivalentModifierMask = [definition[@"modifiers"] unsignedIntegerValue];
        [hints addObject:@{@"item":item, @"key":key, @"modifiers":@(item.keyEquivalentModifierMask)}];
    }
}

// Keep Wails' original root and complete item tree in place. Its context keeps
// the root pointer and can reinstall it, so moving items to a replacement menu
// would empty the application menu on queued updates. An ivar-free, per-class
// subclass guards each menu's lookup, including direct submenu calls. It does not
// change WailsMenu globally.
static void decorateMenu(NSMenu *menu, NSArray *definitions) {
    if (!menu) return;
    if (!objc_getAssociatedObject(menu, &shortcutHintsKey)) {
        Class original = object_getClass(menu);
        NSString *name = [@"PostilaatikkoHints_" stringByAppendingString:NSStringFromClass(original)];
        Class decorated = NSClassFromString(name);
        if (!decorated) {
            decorated = objc_allocateClassPair(original, name.UTF8String, 0);
            Method method = class_getInstanceMethod(original, @selector(performKeyEquivalent:));
            class_addMethod(decorated, @selector(performKeyEquivalent:), (IMP)performHintKeyEquivalent, method_getTypeEncoding(method));
            objc_registerClassPair(decorated);
        }
        objc_setAssociatedObject(menu, &shortcutBaseClassKey, original, OBJC_ASSOCIATION_ASSIGN);
        object_setClass(menu, decorated);
    }
    NSMutableArray *hints = [NSMutableArray array];
    applyHints(menu, definitions, hints);
    objc_setAssociatedObject(menu, &shortcutHintsKey, hints, OBJC_ASSOCIATION_RETAIN_NONATOMIC);
}

static NSString *const aboutIdentifier = @"app.about";

// A Mac app has About in the app menu, where Wails puts an item with a dialog of
// its own. It takes over the catalog's About item, which has the same name in the
// Help menu and is hidden there. Until the page answers, Wails' dialog opens.
static void useOwnAbout(NSMenu *root, NSString *name) {
    if (!name.length) return;
    NSMenuItem *about = nil, *own = nil;
    for (NSMenuItem *top in root.itemArray) {
        for (NSMenuItem *item in top.submenu.itemArray) {
            if (item.action == NSSelectorFromString(@"About")) about = item;
            else if (item.action && top != root.itemArray.firstObject && [item.title isEqualToString:name]) own = item;
        }
    }
    if (!own || (!about && !own.hidden)) return;
    own.hidden = YES;
    if (!about || !own.enabled) return;
    about.title = name;
    about.identifier = aboutIdentifier;
    about.target = own.target;
    about.action = own.action;
}

// Wails writes its app and Window menus in English on every rebuild. Rename
// them by action, which no catalog item shares; anything unnamed stays as is.
static void nameSystemMenus(NSMenu *root, NSDictionary *names) {
    if (![names isKindOfClass:[NSDictionary class]]) return;
    useOwnAbout(root, names[@"About"]);
    for (NSMenuItem *top in root.itemArray) {
        for (NSMenuItem *item in top.submenu.itemArray) {
            if (!item.action) continue;
            NSString *name = names[NSStringFromSelector(item.action)];
            if (name.length) item.title = name;
            if (item.action != @selector(performMiniaturize:)) continue;
            NSString *window = names[@"window"];
            if (window.length) { top.title = window; top.submenu.title = window; }
        }
    }
}

// Takes an item out of the menu Wails put it in, along with a separator that
// would be left at an end or beside another one.
static NSMenuItem *takeItem(NSMenu *root, NSMenu *except, NSString *title) {
    for (NSMenuItem *top in root.itemArray) {
        NSMenu *menu = top.submenu;
        NSInteger index = menu && menu != except ? [menu indexOfItemWithTitle:title] : -1;
        if (index < 0) continue;
        NSMenuItem *item = [[[menu itemAtIndex:index] retain] autorelease];
        [menu removeItemAtIndex:index];
        BOOL first = index == 0, last = index == menu.numberOfItems;
        if ((first || [menu itemAtIndex:index - 1].separatorItem) && (last || [menu itemAtIndex:index].separatorItem)) {
            if (!last) [menu removeItemAtIndex:index];
            else if (!first) [menu removeItemAtIndex:index - 1];
        }
        return item;
    }
    return nil;
}

// A Mac has Check for Updates and Settings in the app menu, after About; the
// catalog, which other systems show as it is, has them elsewhere. The items are
// moved, not copied, so Wails' own state and handlers stay on them. Returns the
// app menu, and in hints what decorateMenu needs for the moved items.
static NSMenu *fillAppMenu(NSMenu *root, NSArray *definitions, NSMutableArray *hints) {
    NSMenu *app = nil;
    for (NSMenuItem *top in root.itemArray) {
        for (NSMenuItem *item in top.submenu.itemArray) {
            if (item.action == NSSelectorFromString(@"Quit")) app = top.submenu;
        }
    }
    if (!app || ![definitions isKindOfClass:[NSArray class]]) return nil;
    NSMenuItem *top = app.itemArray.firstObject;
    BOOL hasAbout = top.action == NSSelectorFromString(@"About") || [top.identifier isEqualToString:aboutIdentifier];
    NSInteger next = hasAbout ? 1 : 0;
    for (NSDictionary *definition in definitions) {
        NSMenuItem *item = nil;
        for (NSMenuItem *candidate in app.itemArray) {
            if ([candidate.identifier isEqualToString:definition[@"id"]]) item = candidate;
        }
        if (item) {
            next = [app indexOfItem:item] + 1;
        } else {
            item = takeItem(root, app, definition[@"title"]);
            if (!item) continue;
            item.identifier = definition[@"id"];
            [app insertItem:item atIndex:next++];
        }
        // Each of them ends a group.
        if (next < app.numberOfItems && ![app itemAtIndex:next].separatorItem) {
            [app insertItem:[NSMenuItem separatorItem] atIndex:next];
        }
        next++;
        item.title = definition[@"name"] ?: definition[@"title"];
        NSMutableDictionary *hint = [[definition mutableCopy] autorelease];
        hint[@"title"] = item.title;
        [hints addObject:hint];
    }
    return app;
}

static void decorateMenus(NSMenu *root, NSDictionary *decoration) {
    NSMutableArray *appHints = [NSMutableArray array];
    NSMenu *app = fillAppMenu(root, decoration[@"appMenu"], appHints);
    decorateMenu(root, decoration[@"hints"]);
    if (app) {
        decorateMenu(app, appHints);
        // A lookup from the root must leave these keys to the page as well.
        NSMutableArray *all = objc_getAssociatedObject(root, &shortcutHintsKey);
        [all addObjectsFromArray:objc_getAssociatedObject(app, &shortcutHintsKey)];
    }
    nameSystemMenus(root, decoration[@"system"]);
}

// Wails queues whole-menu replacement on the main queue. Follow it on that same
// queue and capture the current tree, including contextual Event/Contact menus.
void postilaatikkoDecorateMenu(const char *json) {
    @autoreleasepool {
    NSData *data = [[NSString stringWithUTF8String:json] dataUsingEncoding:NSUTF8StringEncoding];
    NSDictionary *decoration = [NSJSONSerialization JSONObjectWithData:data options:0 error:nil];
    if (![decoration isKindOfClass:[NSDictionary class]]) return;
    if (![decoration[@"hints"] isKindOfClass:[NSArray class]]) return;
    dispatch_async(dispatch_get_main_queue(), ^{
        @autoreleasepool {
            decorateMenus(NSApp.mainMenu, decoration);
        }
    });
    }
}
