/* CS-34: a check that fails with no canon_eval traps. Built with -DUSER_TRAP, the program's own CANON_C_TRAP(),
 * defined before the header, is the one called: it exits with status 3. Reaching the end exits 0. */
#include <stdlib.h>

#ifdef USER_TRAP
static void user_trap(void) { exit(3); }
#define CANON_C_TRAP() user_trap()
#endif

#include "canon_c.h"

int main(void) {
    canon_c_width_fault(NULL);
    return 0;
}
