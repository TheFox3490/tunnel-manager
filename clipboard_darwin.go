//go:build darwin && cgo && !ios

package main

/*
#import <AppKit/AppKit.h>
static NSPasteboard *secretBoard(void){
#ifdef TM_ISOLATED_BOARD
 return [NSPasteboard pasteboardWithName:@"local.tunnelmanager.isolated-smoke.7"];
#else
 return [NSPasteboard generalPasteboard];
#endif
}
static long writePrivate(void *p,int n){
 @autoreleasepool {
  NSPasteboard *board=secretBoard();
  NSPasteboardItem *item=[[[NSPasteboardItem alloc] init] autorelease];
  if(![item setData:[NSData dataWithBytes:p length:n] forType:NSPasteboardTypeString])return -1;
  [item setString:@"" forType:@"org.nspasteboard.ConcealedType"];
  [item setString:@"" forType:@"org.nspasteboard.TransientType"];
  [board prepareForNewContentsWithOptions:NSPasteboardContentsCurrentHostOnly];
  if(![board writeObjects:@[item]])return -1;
  return board.changeCount;
 }
}
static void clearPrivate(long generation){
 @autoreleasepool{
  NSPasteboard *board=secretBoard();
  if(board.changeCount==generation)[board clearContents];
 }
}
*/
import "C"
import "unsafe"

func putSecret(data []byte) func() {
	if len(data) == 0 {
		return nil
	}
	id := C.writePrivate(unsafe.Pointer(&data[0]), C.int(len(data)))
	if id < 0 {
		return nil
	}
	return func() { C.clearPrivate(id) }
}
