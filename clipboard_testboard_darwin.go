//go:build isolatedboard && darwin && cgo && !ios

package main

/*
#cgo CFLAGS: -DTM_ISOLATED_BOARD
#import <AppKit/AppKit.h>
static int readTest(){
 @autoreleasepool {
  NSPasteboard *p=[NSPasteboard pasteboardWithName:@"local.tunnelmanager.isolated-smoke.7"];
  NSString *s=[p stringForType:NSPasteboardTypeString];
  if(s==nil)return 0;
  if([s isEqualToString:@"Секрет ✓"])return 1;
  return 2;
 }
}
*/
import "C"

func boardState() int { return int(C.readTest()) }
