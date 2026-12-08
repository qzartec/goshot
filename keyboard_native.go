//go:build cgo

package main

/*
#cgo LDFLAGS: -ldl
#include <dlfcn.h>
#include <stdint.h>
#include <stdlib.h>

typedef struct {
 void *lib,*context,*keymap,*state,*table,*compose;
 void *(*context_new)(int);
 void *(*keymap_new_from_string)(void*,const char*,int,int);
 void *(*state_new)(void*);
 int (*state_update_mask)(void*,uint32_t,uint32_t,uint32_t,uint32_t,uint32_t,uint32_t);
 uint32_t (*state_key_get_utf32)(void*,uint32_t);
 uint32_t (*state_key_get_one_sym)(void*,uint32_t);
 int (*keymap_key_repeats)(void*,uint32_t);
 void *(*compose_table_new_from_locale)(void*,const char*,int);
 void *(*compose_state_new)(void*,int);
 int (*compose_state_feed)(void*,uint32_t);
 int (*compose_state_get_status)(void*);
 uint32_t (*compose_state_get_one_sym)(void*);
 void (*compose_state_reset)(void*);
 uint32_t (*keysym_to_utf32)(uint32_t);
 void (*context_unref)(void*);
 void (*keymap_unref)(void*);
 void (*state_unref)(void*);
 void (*compose_table_unref)(void*);
 void (*compose_state_unref)(void*);
} goshot_keyboard;

static void keyboard_free(goshot_keyboard *k) {
 if(!k) return;
 if(k->compose && k->compose_state_unref) k->compose_state_unref(k->compose);
 if(k->table && k->compose_table_unref) k->compose_table_unref(k->table);
 if(k->state && k->state_unref) k->state_unref(k->state);
 if(k->keymap && k->keymap_unref) k->keymap_unref(k->keymap);
 if(k->context && k->context_unref) k->context_unref(k->context);
 if(k->lib) dlclose(k->lib);
 free(k);
}
#define LOAD(name) k->name=dlsym(k->lib,"xkb_" #name); if(!k->name) {keyboard_free(k); return NULL;}
static goshot_keyboard *keyboard_new(const char *map,const char *locale) {
 goshot_keyboard *k=calloc(1,sizeof(*k));
 if(!k) return NULL;
 k->lib=dlopen("libxkbcommon.so.0",RTLD_NOW|RTLD_LOCAL);
 if(!k->lib){keyboard_free(k); return NULL;}
 LOAD(context_new); LOAD(keymap_new_from_string); LOAD(state_new);
 LOAD(state_update_mask); LOAD(state_key_get_utf32); LOAD(state_key_get_one_sym);
 LOAD(keymap_key_repeats); LOAD(context_unref); LOAD(keymap_unref); LOAD(state_unref);
 LOAD(compose_table_new_from_locale); LOAD(compose_state_new); LOAD(compose_state_feed);
 LOAD(compose_state_get_status); LOAD(compose_state_get_one_sym); LOAD(compose_state_reset);
 LOAD(compose_table_unref); LOAD(compose_state_unref); LOAD(keysym_to_utf32);
 k->context=k->context_new(0);
 if(k->context) k->keymap=k->keymap_new_from_string(k->context,map,1,0);
 if(k->keymap) k->state=k->state_new(k->keymap);
 if(!k->state){keyboard_free(k); return NULL;}
 k->table=k->compose_table_new_from_locale(k->context,locale,0);
 if(k->table) k->compose=k->compose_state_new(k->table,0);
 return k;
}
static void keyboard_update(goshot_keyboard*k,uint32_t d,uint32_t l,uint32_t locked,uint32_t group) {
 k->state_update_mask(k->state,d,l,locked,0,0,group);
}
static uint32_t keyboard_rune(goshot_keyboard*k,uint32_t code) {
 if(k->compose) {
  uint32_t sym=k->state_key_get_one_sym(k->state,code+8);
  k->compose_state_feed(k->compose,sym);
  int status=k->compose_state_get_status(k->compose);
  if(status==1) return 0;
  if(status==2) {
   uint32_t r=k->keysym_to_utf32(k->compose_state_get_one_sym(k->compose));
   k->compose_state_reset(k->compose); return r;
  }
  if(status==3) { k->compose_state_reset(k->compose); return 0; }
 }
 return k->state_key_get_utf32(k->state,code+8);
}
static int keyboard_repeats(goshot_keyboard*k,uint32_t code) {return k->keymap_key_repeats(k->keymap,code+8);}
*/
import "C"
import (
	"os"
	"unicode"
	"unsafe"
)

type nativeKeyboard struct{ ptr *C.goshot_keyboard }

func newNativeKeyboard(data string) *nativeKeyboard {
	locale := os.Getenv("LC_ALL")
	if locale == "" {
		locale = os.Getenv("LC_CTYPE")
	}
	if locale == "" {
		locale = os.Getenv("LANG")
	}
	if locale == "" {
		locale = "C.UTF-8"
	}
	keymap, lang := C.CString(data), C.CString(locale)
	defer C.free(unsafe.Pointer(keymap))
	defer C.free(unsafe.Pointer(lang))
	p := C.keyboard_new(keymap, lang)
	if p == nil {
		return nil
	}
	return &nativeKeyboard{p}
}
func (k *nativeKeyboard) close() {
	if k == nil || k.ptr == nil {
		return
	}
	C.keyboard_free(k.ptr)
	k.ptr = nil
}
func (k *nativeKeyboard) update(d, l, locked, group uint32) {
	if k == nil || k.ptr == nil {
		return
	}
	C.keyboard_update(k.ptr, C.uint32_t(d), C.uint32_t(l), C.uint32_t(locked), C.uint32_t(group))
}
func (k *nativeKeyboard) keyRune(code uint32) (rune, bool) {
	if k == nil || k.ptr == nil {
		return 0, false
	}
	r := rune(C.keyboard_rune(k.ptr, C.uint32_t(code)))
	return r, r != 0 && !unicode.IsControl(r)
}
func (k *nativeKeyboard) repeats(code uint32) bool {
	if k == nil || k.ptr == nil {
		return false
	}
	return C.keyboard_repeats(k.ptr, C.uint32_t(code)) != 0
}
