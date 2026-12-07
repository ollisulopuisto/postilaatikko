#import <Cocoa/Cocoa.h>
#import <WebKit/WebKit.h>
#import <PDFKit/PDFKit.h>

// One print job: an offscreen window holding a WKWebView. WKWebView prints
// blank pages unless its view sits in a window, so the window is real but
// placed far off screen and never shown.
@interface PLPrintJob : NSObject <WKNavigationDelegate>
@property(strong) NSWindow *window;
@property(strong) WKWebView *web;
@property(copy) NSString *title;
@property(copy) NSString *pdfPath; // nil: interactive dialog
@property int result;              // -1 running, 0 done, 2 failed
@end

static NSMutableSet<PLPrintJob *> *plJobs;

@implementation PLPrintJob
- (instancetype)initWithHTML:(NSString *)html title:(NSString *)title pdfPath:(NSString *)pdfPath {
  if ((self = [super init])) {
    _title = [title copy];
    _pdfPath = [pdfPath copy];
    _result = -1;
    NSRect frame = NSMakeRect(-10000, -10000, 800, 1100);
    _window = [[NSWindow alloc] initWithContentRect:frame styleMask:NSWindowStyleMaskBorderless backing:NSBackingStoreBuffered defer:NO];
    _window.releasedWhenClosed = NO;
    _web = [[WKWebView alloc] initWithFrame:NSMakeRect(0, 0, 800, 1100) configuration:[WKWebViewConfiguration new]];
    _web.navigationDelegate = self;
    _window.contentView = _web;
    if (!plJobs) plJobs = [NSMutableSet set];
    [plJobs addObject:self];
    [_web loadHTMLString:html baseURL:nil];
  }
  return self;
}

- (void)webView:(WKWebView *)webView didFinishNavigation:(WKNavigation *)navigation {
  NSPrintInfo *info = [[NSPrintInfo sharedPrintInfo] copy];
  info.horizontalPagination = NSPrintingPaginationModeFit;
  info.verticalPagination = NSPrintingPaginationModeAutomatic;
  info.verticallyCentered = NO;
  info.topMargin = info.bottomMargin = 36;
  info.leftMargin = info.rightMargin = 36;
  if (self.pdfPath) {
    info.jobDisposition = NSPrintSaveJob;
    info.dictionary[NSPrintJobSavingURL] = [NSURL fileURLWithPath:self.pdfPath];
  }
  NSPrintOperation *op = [webView printOperationWithPrintInfo:info];
  op.jobTitle = self.title;
  op.showsPrintPanel = self.pdfPath == nil;
  op.showsProgressPanel = self.pdfPath == nil;
  // Without a frame the print view lays out at zero size and prints nothing.
  op.view.frame = webView.bounds;
  // Always the asynchronous, window-modal form: the synchronous runOperation
  // blocks the main thread that WebKit needs to lay out the pages, and hangs.
  // Without an app window (and when saving a PDF) the offscreen window hosts it.
  NSWindow *parent = self.pdfPath ? nil : (NSApp.keyWindow ?: NSApp.mainWindow);
  [op runOperationModalForWindow:(parent ?: self.window) delegate:self didRunSelector:@selector(printOperationDidRun:success:contextInfo:) contextInfo:NULL];
}

- (void)printOperationDidRun:(NSPrintOperation *)op success:(BOOL)success contextInfo:(void *)contextInfo {
  // A cancelled dialog is not a failure; a failed PDF save is. AppKit may call
  // this on its print thread; window cleanup must happen on the main thread.
  int result = (success || !self.pdfPath) ? 0 : 2;
  dispatch_async(dispatch_get_main_queue(), ^{ [self finish:result]; });
}

- (void)webView:(WKWebView *)webView didFailNavigation:(WKNavigation *)navigation withError:(NSError *)error {
  [self finish:2];
}

- (void)webView:(WKWebView *)webView didFailProvisionalNavigation:(WKNavigation *)navigation withError:(NSError *)error {
  [self finish:2];
}

- (void)finish:(int)result {
  self.result = result;
  self.web.navigationDelegate = nil;
  [self.window close];
  [plJobs removeObject:self];
}
@end

void plPrintHTML(const char *html, const char *title) {
  NSString *h = [NSString stringWithUTF8String:html];
  NSString *t = [NSString stringWithUTF8String:title ?: ""];
  dispatch_async(dispatch_get_main_queue(), ^{
    (void)[[PLPrintJob alloc] initWithHTML:h title:t pdfPath:nil];
  });
}

int plPrintHTMLToPDF(const char *html, const char *title, const char *path, double timeoutSeconds) {
  [NSApplication sharedApplication];
  PLPrintJob *job = [[PLPrintJob alloc] initWithHTML:[NSString stringWithUTF8String:html]
                                               title:[NSString stringWithUTF8String:title]
                                             pdfPath:[NSString stringWithUTF8String:path]];
  NSDate *deadline = [NSDate dateWithTimeIntervalSinceNow:timeoutSeconds];
  while (job.result < 0 && [deadline timeIntervalSinceNow] > 0) {
    [[NSRunLoop currentRunLoop] runMode:NSDefaultRunLoopMode beforeDate:[NSDate dateWithTimeIntervalSinceNow:0.05]];
  }
  if (job.result < 0) return 1;
  return job.result;
}

char *plPDFText(const char *path) {
  PDFDocument *doc = [[PDFDocument alloc] initWithURL:[NSURL fileURLWithPath:[NSString stringWithUTF8String:path]]];
  NSString *text = doc.string;
  if (!text) return NULL;
  return strdup(text.UTF8String);
}
