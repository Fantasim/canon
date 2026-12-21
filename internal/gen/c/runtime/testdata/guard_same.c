/* CS-33: two copies of one canon_c.h, the same stamp, meet in one translation unit. */
#include "canon_c.h"
#include "copy/canon_c.h"

int guard_same(void);
int guard_same(void) { return CANON_C_LE_LOAD; }
