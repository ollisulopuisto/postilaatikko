//go:build darwin && sparkle

#import <Foundation/Foundation.h>
#import <Sparkle/Sparkle.h>
#include <stdbool.h>

// Supplies the feed: one appcast per architecture, chosen in Go.
@interface PostiSparkleDelegate : NSObject <SPUUpdaterDelegate>
@property(copy) NSString *feed;
@end
@implementation PostiSparkleDelegate
- (nullable NSString *)feedURLStringForUpdater:(SPUUpdater *)updater { return self.feed; }
@end

static SPUStandardUpdaterController *controller = nil;
static PostiSparkleDelegate *delegate = nil;

// Sparkle's UI must be created and driven on the main thread.
static void onMain(dispatch_block_t block) {
  if ([NSThread isMainThread]) block();
  else dispatch_async(dispatch_get_main_queue(), block);
}

void postiSparkleStart(bool automaticChecks, const char *feedURL) {
  NSString *feed = [NSString stringWithUTF8String:feedURL];
  onMain(^{
    if (controller != nil) return;
    delegate = [PostiSparkleDelegate new];
    delegate.feed = feed;
    controller = [[SPUStandardUpdaterController alloc] initWithStartingUpdater:NO updaterDelegate:delegate userDriverDelegate:nil];
    controller.updater.automaticallyChecksForUpdates = automaticChecks;
    NSError *error = nil;
    if (![controller.updater startUpdater:&error]) {
      NSLog(@"Sparkle failed to start: %@", error);
    }
  });
}

void postiSparkleCheck(void) {
  onMain(^{
    if (controller != nil) [controller checkForUpdates:nil];
  });
}

void postiSparkleSetAutomaticChecks(bool enabled) {
  onMain(^{
    if (controller != nil) controller.updater.automaticallyChecksForUpdates = enabled;
  });
}
