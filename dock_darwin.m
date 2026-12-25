//go:build darwin && cgo && !ios

#import <AppKit/AppKit.h>
extern void tunnelReopen(void);

@interface TunnelReopenHandler : NSObject
@end

@implementation TunnelReopenHandler
- (void)reopen:(NSAppleEventDescriptor *)event reply:(NSAppleEventDescriptor *)reply {
    tunnelReopen();
}
@end

// Keep GLFW's application delegate intact.
void installReopenHandler(void) {
    static TunnelReopenHandler *handler;
    handler = [TunnelReopenHandler new];
    [[NSAppleEventManager sharedAppleEventManager] setEventHandler:handler
        andSelector:@selector(reopen:reply:) forEventClass:kCoreEventClass
        andEventID:kAEReopenApplication];
}
