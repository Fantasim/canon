#include <stdint.h>
/* ADR-0031 CBR-03: the per-kind contexts. */
typedef struct k0 { const unsigned char *b_; uint32_t head_; } k0;                                         /* record value */
typedef struct tstr { const unsigned char *b_; uint32_t head_, rows_, dir_, key_ends_, key_bytes_, order_, retired_; } tstr; /* table, String keys */
typedef struct kstr { const unsigned char *b_; uint32_t head_, rows_, dir_, key_ends_, key_bytes_, order_; } kstr;           /* keyed list, String keys */
typedef struct tcod { const unsigned char *b_; uint32_t head_, rows_, dir_, keys_, order_, retired_; } tcod;                 /* coded table */
typedef struct kint { const unsigned char *b_; uint32_t head_, rows_, dir_, keys_, order_; } kint;                           /* keyed list, integer/enum keys */
#if UINTPTR_MAX > 0xFFFFFFFFu
int s[(sizeof(k0)==16 && sizeof(tstr)==40 && sizeof(kstr)==32 && sizeof(tcod)==32 && sizeof(kint)==32)?1:-1];
#else
int s[(sizeof(k0)==8 && sizeof(tstr)==32 && sizeof(kstr)==28 && sizeof(tcod)==28 && sizeof(kint)==24)?1:-1];
#endif
