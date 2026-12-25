//go:build darwin && cgo

package vault

/*
#cgo CFLAGS: -x objective-c
#cgo LDFLAGS: -framework Foundation -framework Security -framework LocalAuthentication
#import <Foundation/Foundation.h>
#import <Security/Security.h>
#import <LocalAuthentication/LocalAuthentication.h>

static OSStatus secret(const char *account, int action, void *bytes, int size, CFDataRef *out){
 @autoreleasepool {
  NSString *name=[NSString stringWithUTF8String:account];
  NSString *service=[name hasPrefix:@"data-"] ? @"Tunnel Manager Data" : @"Tunnel Manager SSH";
  NSDictionary *key=@{(id)kSecClass:(id)kSecClassGenericPassword,
                       (id)kSecAttrService:service,
                       (id)kSecAttrAccount:name};
  if(action==2) return SecItemDelete((CFDictionaryRef)key);
  NSMutableDictionary *query=[NSMutableDictionary dictionaryWithDictionary:key];
  if(action==3){
   query[(id)kSecMatchLimit]= (id)kSecMatchLimitOne;
   LAContext *ctx=[[[LAContext alloc] init] autorelease];
   ctx.interactionNotAllowed=YES;
   query[(id)kSecUseAuthenticationContext]=ctx;
   return SecItemCopyMatching((CFDictionaryRef)query,NULL);
  }
  if(action==0){
   query[(id)kSecReturnData]=@YES;
   query[(id)kSecMatchLimit]=(id)kSecMatchLimitOne;
   return SecItemCopyMatching((CFDictionaryRef)query,(CFTypeRef *)out);
  }
  NSData *data=[NSData dataWithBytes:bytes length:size];
  query[(id)kSecValueData]=data;
  OSStatus result=SecItemAdd((CFDictionaryRef)query,NULL);
  if(result==errSecDuplicateItem)
    return SecItemUpdate((CFDictionaryRef)key,(CFDictionaryRef)@{(id)kSecValueData:data});
  return result;
 }
}
*/
import "C"

import (
	"errors"
	"unsafe"
)

const Supported = true

var errAccess = errors.New("Нет доступа к Связке ключей. Введите фразу вручную.")

func Read(account string) ([]byte, error) {
	a := C.CString(account)
	defer C.free(unsafe.Pointer(a))
	var data C.CFDataRef
	if C.secret(a, 0, nil, 0, &data) != 0 || data == 0 {
		return nil, errAccess
	}
	defer C.CFRelease(C.CFTypeRef(data))
	return C.GoBytes(unsafe.Pointer(C.CFDataGetBytePtr(data)), C.int(C.CFDataGetLength(data))), nil
}

func Save(account string, pass []byte) error {
	a := C.CString(account)
	defer C.free(unsafe.Pointer(a))
	if len(pass) == 0 || C.secret(a, 1, unsafe.Pointer(&pass[0]), C.int(len(pass)), nil) != 0 {
		return errors.New("Не удалось сохранить фразу в Связке ключей.")
	}
	return nil
}

func Forget(account string) error {
	a := C.CString(account)
	defer C.free(unsafe.Pointer(a))
	if code := C.secret(a, 2, nil, 0, nil); code != 0 && code != C.errSecItemNotFound {
		return errors.New("Не удалось удалить фразу из Связки ключей.")
	}
	return nil
}

// Has checks metadata only. Opening a data form does not read the password.
func Has(account string) (bool, error) {
	a := C.CString(account)
	defer C.free(unsafe.Pointer(a))
	switch C.secret(a, 3, nil, 0, nil) {
	case 0:
		return true, nil
	case C.errSecItemNotFound:
		return false, nil
	default:
		return false, errAccess
	}
}
