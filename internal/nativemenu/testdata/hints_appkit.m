// Native integration test, compiled and run by the macOS menu CI job.
#import "../hints_darwin.m"
#include <assert.h>

@interface TestTarget : NSObject
@property(nonatomic) NSInteger calls;
- (void)invoke:(id)sender;
@end
@implementation TestTarget
- (void)invoke:(id)sender { self.calls++; }
@end

// Wails uses an NSMenu subclass. Preserve its identity, subclass behavior and
// original item instances while adding display-only equivalents.
@interface TestFrameworkMenu : NSMenu
@property(nonatomic) NSInteger lookups;
@end
@implementation TestFrameworkMenu
- (BOOL)performKeyEquivalent:(NSEvent *)event {
    self.lookups++;
    return [super performKeyEquivalent:event];
}
@end

static NSEvent *keyEvent(NSString *key, NSEventModifierFlags flags) {
    return [NSEvent keyEventWithType:NSEventTypeKeyDown location:NSZeroPoint
        modifierFlags:flags timestamp:0 windowNumber:0 context:nil characters:key
        charactersIgnoringModifiers:key isARepeat:NO keyCode:0];
}

int main(void) {
    @autoreleasepool {
        [NSApplication sharedApplication];
        TestTarget *target = [[[TestTarget alloc] init] autorelease];
        TestFrameworkMenu *root = [[[TestFrameworkMenu alloc] initWithTitle:@""] autorelease];
        root.autoenablesItems = NO;
        NSMenu *message = [[[NSMenu alloc] initWithTitle:@"Message"] autorelease];
        message.autoenablesItems = NO;
        NSMenuItem *top = [[[NSMenuItem alloc] initWithTitle:@"Message" action:nil keyEquivalent:@""] autorelease];
        top.submenu = message;
        [root addItem:top];
        NSMenuItem *reply = [message addItemWithTitle:@"Reply All" action:@selector(invoke:) keyEquivalent:@""];
        reply.target = target;
        NSMenuItem *toggle = [message addItemWithTitle:@"Toggle Read" action:@selector(invoke:) keyEquivalent:@""];
        toggle.target = target;
        NSMenuItem *copy = [message addItemWithTitle:@"Copy" action:@selector(invoke:) keyEquivalent:@"c"];
        copy.target = target; copy.keyEquivalentModifierMask = NSEventModifierFlagCommand;
        NSMenuItem *role = [message addItemWithTitle:@"Native Role" action:@selector(invoke:) keyEquivalent:@"q"];
        role.target = target; role.keyEquivalentModifierMask = NSEventModifierFlagCommand;
        NSArray *definitions = @[@{@"title":@"Message",@"children":@[
            @{@"title":@"Reply All",@"key":@"r",@"modifiers":@(NSEventModifierFlagCommand|NSEventModifierFlagShift)},
            @{@"title":@"Toggle Read",@"key":@"m",@"modifiers":@0}
        ]}];
        NSApp.mainMenu = root;
        decorateMenu(root,definitions);
        assert(NSApp.mainMenu == root && [root isKindOfClass:[TestFrameworkMenu class]]);
        assert([root itemAtIndex:0] == top && [message itemAtIndex:0] == reply);
        assert([reply.title isEqualToString:@"Reply All"] && [reply.keyEquivalent isEqualToString:@"r"]);
        assert(reply.keyEquivalentModifierMask == (NSEventModifierFlagCommand|NSEventModifierFlagShift));
        assert([toggle.keyEquivalent isEqualToString:@"m"] && toggle.keyEquivalentModifierMask == 0);
        assert(![root performKeyEquivalent:keyEvent(@"r",NSEventModifierFlagCommand|NSEventModifierFlagShift)]);
        assert(![root performKeyEquivalent:keyEvent(@"m",0)]);
        assert(target.calls == 0 && root.lookups == 2);
        assert([reply.keyEquivalent isEqualToString:@"r"] && [toggle.keyEquivalent isEqualToString:@"m"]);
        assert([root performKeyEquivalent:keyEvent(@"c",NSEventModifierFlagCommand)]);
        assert([root performKeyEquivalent:keyEvent(@"q",NSEventModifierFlagCommand)]);
        assert(target.calls == 2);
        // Menu clicks retain the exact original target/action.
        [message performActionForItemAtIndex:0];
        assert(target.calls == 3);
        // A queued Wails reinstall must not encounter an emptied original tree.
        Class decorated = object_getClass(root);
        NSApp.mainMenu = root;
        decorateMenu(root, definitions);
        assert(object_getClass(root) == decorated && root.numberOfItems == 1 && message.numberOfItems == 4);
        assert(![root performKeyEquivalent:keyEvent(@"r",NSEventModifierFlagCommand|NSEventModifierFlagShift)]);
        assert(target.calls == 3);
        // A later framework subclass must not cause recursive super dispatch.
        Class later = objc_allocateClassPair(decorated, "LaterFrameworkMenu", 0);
        objc_registerClassPair(later); object_setClass(root,later);
        assert(![root performKeyEquivalent:keyEvent(@"m",0)]);
        assert(target.calls == 3);
        // Direct submenu lookup must be as safe as application-root lookup.
        assert(![message performKeyEquivalent:keyEvent(@"m",0)]);
        assert(target.calls == 3);
        // Give every audited letter a real enabled menu equivalent before
        // exercising the window path; a no-binding typing test proves nothing.
        NSMutableArray *typingHints = [NSMutableArray array];
        for (NSString *letter in @[@"c",@"f",@"e",@"l",@"h",@"s",@"v",@"g",@"t"]) {
            NSString *title = [@"Typing " stringByAppendingString:letter];
            NSMenuItem *item = [message addItemWithTitle:title action:@selector(invoke:) keyEquivalent:@""];
            item.target = target;
            [typingHints addObject:@{@"title":title,@"key":letter,@"modifiers":@0}];
        }
        [typingHints addObject:@{@"title":@"Toggle Read",@"key":@"m",@"modifiers":@0}];
        decorateMenu(root,@[@{@"title":@"Message",@"children":typingHints}]);
        // Exercise the real NSWindow event path while typing into an editor.
        NSWindow *window = [[[NSWindow alloc] initWithContentRect:NSMakeRect(100,100,500,200)
            styleMask:NSWindowStyleMaskTitled backing:NSBackingStoreBuffered defer:NO] autorelease];
        NSTextView *editor = [[[NSTextView alloc] initWithFrame:NSMakeRect(0,0,500,200)] autorelease];
        window.contentView = editor;
        [window makeKeyAndOrderFront:nil];
        [window makeFirstResponder:editor];
        for (NSString *letter in @[@"c",@"f",@"e",@"l",@"h",@"m",@"s",@"v",@"g",@"t"]) {
            NSEvent *event = [NSEvent keyEventWithType:NSEventTypeKeyDown location:NSZeroPoint
                modifierFlags:0 timestamp:0 windowNumber:window.windowNumber context:nil
                characters:letter charactersIgnoringModifiers:letter isARepeat:NO keyCode:0];
            [window sendEvent:event];
        }
        assert([editor.string isEqualToString:@"cfelhmsvgt"]);
        assert(target.calls == 3);
        [window orderOut:nil];
        while (message.numberOfItems > 4) [message removeItemAtIndex:message.numberOfItems-1];
        decorateMenu(root,definitions);
        // Wails writes the app and Window menus in English. They are renamed by
        // action, with target, shortcut and other items left alone.
        NSMenu *appMenu = [[[NSMenu alloc] initWithTitle:@"Postilaatikko"] autorelease];
        appMenu.autoenablesItems = NO; // As in Wails.
        NSMenuItem *appTop = [root addItemWithTitle:@"Postilaatikko" action:nil keyEquivalent:@""];
        appTop.submenu = appMenu;
        NSMenuItem *quit = [appMenu addItemWithTitle:@"Quit Postilaatikko" action:NSSelectorFromString(@"Quit") keyEquivalent:@"q"];
        quit.target = target;
        NSMenu *windowMenu = [[[NSMenu alloc] initWithTitle:@"Window"] autorelease];
        NSMenuItem *windowTop = [root addItemWithTitle:@"Window" action:nil keyEquivalent:@""];
        windowTop.submenu = windowMenu;
        NSMenuItem *minimize = [windowMenu addItemWithTitle:@"Minimize" action:@selector(performMiniaturize:) keyEquivalent:@"m"];
        NSMenuItem *zoom = [windowMenu addItemWithTitle:@"Zoom" action:@selector(performZoom:) keyEquivalent:@""];
        NSDictionary *names = @{@"window":@"Ikkuna",@"performMiniaturize:":@"Pienennä",@"Quit":@"Lopeta Postilaatikko"};
        for (int pass = 0; pass < 2; pass++) { // Repeated on every menu rebuild.
            nameSystemMenus(root, names);
            assert([windowTop.title isEqualToString:@"Ikkuna"] && [windowMenu.title isEqualToString:@"Ikkuna"]);
            assert([minimize.title isEqualToString:@"Pienennä"] && [minimize.keyEquivalent isEqualToString:@"m"]);
            assert([zoom.title isEqualToString:@"Zoom"]);
            assert([quit.title isEqualToString:@"Lopeta Postilaatikko"] && quit.target == target);
            assert([appTop.title isEqualToString:@"Postilaatikko"] && [top.title isEqualToString:@"Message"]);
            assert([reply.title isEqualToString:@"Reply All"]);
        }
        nameSystemMenus(root, nil);
        assert([windowTop.title isEqualToString:@"Ikkuna"]);
        // About is in the app menu, as on every Mac, but opens the app's own
        // dialog: Wails' item takes over the Help menu's one, which is hidden.
        TestTarget *wails = [[[TestTarget alloc] init] autorelease];
        NSMenuItem *about = [appMenu insertItemWithTitle:@"About Postilaatikko" action:NSSelectorFromString(@"About") keyEquivalent:@"" atIndex:0];
        about.target = wails;
        NSMenu *help = [[[NSMenu alloc] initWithTitle:@"Ohje"] autorelease];
        help.autoenablesItems = NO;
        NSMenuItem *helpTop = [root addItemWithTitle:@"Ohje" action:nil keyEquivalent:@""];
        helpTop.submenu = help;
        NSMenuItem *own = [help addItemWithTitle:@"Tietoja Postilaatikosta" action:@selector(invoke:) keyEquivalent:@""];
        own.target = target; own.enabled = NO;
        NSDictionary *aboutNames = @{@"About":@"Tietoja Postilaatikosta"};
        nameSystemMenus(root, aboutNames);
        assert([about.title isEqualToString:@"Tietoja Postilaatikosta"] && own.hidden);
        assert(about.target == wails); // The page is not ready to answer yet.
        own.enabled = YES;
        for (int pass = 0; pass < 2; pass++) {
            nameSystemMenus(root, aboutNames);
            assert(about.target == target && about.action == @selector(invoke:));
            assert(!about.hidden && own.hidden);
        }
        assert(quit.target == target && [quit.title isEqualToString:@"Lopeta Postilaatikko"]);
        // Check for Updates and Settings are in the app menu after About, not in the
        // menus where the catalog has them (owner 2026-12-27).
        [appMenu insertItem:[NSMenuItem separatorItem] atIndex:1];
        NSMenuItem *update = [help addItemWithTitle:@"Tarkista päivitykset…" action:@selector(invoke:) keyEquivalent:@""];
        update.target = target; update.enabled = NO;
        NSMenu *mailbox = [[[NSMenu alloc] initWithTitle:@"Postilaatikko"] autorelease];
        mailbox.autoenablesItems = NO;
        NSMenuItem *mailboxTop = [root addItemWithTitle:@"Postilaatikko" action:nil keyEquivalent:@""];
        mailboxTop.submenu = mailbox;
        [mailbox addItemWithTitle:@"Tyhjennä roskakori…" action:@selector(invoke:) keyEquivalent:@""];
        [mailbox addItem:[NSMenuItem separatorItem]];
        NSMenuItem *settings = [mailbox addItemWithTitle:@"Avaa asetukset…" action:@selector(invoke:) keyEquivalent:@""];
        settings.target = target;
        NSArray *moved = @[
            @{@"id":@"app.checkForUpdates",@"title":@"Tarkista päivitykset…"},
            @{@"id":@"app.preferences",@"title":@"Avaa asetukset…",@"name":@"Asetukset…",@"key":@",",@"modifiers":@(NSEventModifierFlagCommand)}];
        for (int pass = 0; pass < 2; pass++) { // Two passes can meet the same menus.
            decorateMenus(root, @{@"hints":@[],@"appMenu":moved,@"system":aboutNames});
            NSArray *titles = [appMenu.itemArray valueForKey:@"title"];
            NSArray *want = @[@"Tietoja Postilaatikosta",@"Tarkista päivitykset…",@"",@"Asetukset…",@"",@"Lopeta Postilaatikko"];
            if (![titles isEqualToArray:want]) { NSLog(@"app menu: %@", titles); return 1; }
            assert([help indexOfItem:update] == -1 && [mailbox indexOfItem:settings] == -1);
            assert(mailbox.numberOfItems == 1); // No separator left hanging.
            assert(!update.enabled && settings.enabled && settings.target == target);
            // ⌘, is shown, but the page still owns the key.
            assert([settings.keyEquivalent isEqualToString:@","]);
            NSInteger before = target.calls;
            assert(![root performKeyEquivalent:keyEvent(@",",NSEventModifierFlagCommand)]);
            assert(![appMenu performKeyEquivalent:keyEvent(@",",NSEventModifierFlagCommand)]);
            assert(target.calls == before && [settings.keyEquivalent isEqualToString:@","]);
        }
        [appMenu performActionForItemAtIndex:3];
        assert(target.calls == 4); target.calls = 3;
        // A window whose app menu has no About item gets both on top.
        NSMenu *plain = [[[NSMenu alloc] initWithTitle:@"Postilaatikko"] autorelease];
        [plain addItemWithTitle:@"Quit" action:NSSelectorFromString(@"Quit") keyEquivalent:@"q"];
        appTop.submenu = plain;
        [appMenu removeItem:update]; [appMenu removeItem:settings];
        update.identifier = nil; settings.identifier = nil; settings.title = @"Avaa asetukset…";
        [help addItem:update]; [mailbox addItem:settings];
        decorateMenus(root, @{@"hints":@[],@"appMenu":moved});
        assert([[plain.itemArray valueForKey:@"title"] isEqualToArray:(@[@"Tarkista päivitykset…",@"",@"Asetukset…",@"",@"Quit"])]);
        [root removeItem:mailboxTop];
        [root removeItem:helpTop];
        [root removeItem:windowTop]; [root removeItem:appTop];
        // Disabled native actions remain disabled.
        copy.enabled = NO;
        // AppKit can return YES for a disabled match (consumed, not invoked).
        // The invariant is that its target must not run, not event propagation.
        [root performKeyEquivalent:keyEvent(@"c",NSEventModifierFlagCommand)];
        assert(target.calls == 3);
        if (getenv("POSTI_MENU_SCREENSHOT")) {
            // Capture an actual AppKit popup when the runner has a WindowServer.
            // Capture failure is nonfatal; assertions above remain mandatory.
            [NSApp activateIgnoringOtherApps:YES];
            NSTimer *timer = [NSTimer timerWithTimeInterval:1 repeats:NO block:^(NSTimer *timer) {
                NSTask *capture = [[[NSTask alloc] init] autorelease];
                capture.launchPath = @"/usr/sbin/screencapture";
                capture.arguments = @[@"-x", [NSString stringWithUTF8String:getenv("POSTI_MENU_SCREENSHOT")]];
                [capture launch]; [capture waitUntilExit];
                [message cancelTracking];
            }];
            [[NSRunLoop mainRunLoop] addTimer:timer forMode:NSRunLoopCommonModes];
            [message popUpMenuPositioningItem:nil atLocation:NSMakePoint(150,500) inView:nil];
        }
        puts("AppKit shortcut column and keyboard ownership tests passed");
    }
    return 0;
}
