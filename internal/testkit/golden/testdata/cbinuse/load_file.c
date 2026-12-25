/* load() over files in the current directory: each read once into a static buffer. fopen and fread may allocate inside
 * the C library; this file, the program and the readers call no allocator. */
#include "load.h"

#include <stdio.h>

#define ARENA_BYTES (512u * 1024u)
#define NAME_BYTES 64

static uint8_t arena[ARENA_BYTES];
static size_t used;

const uint8_t *load(const char *name, size_t *len) {
    char path[NAME_BYTES];
    uint8_t *at = arena + used;
    size_t got;
    FILE *f;

    (void)snprintf(path, sizeof path, "%s.cbin", name);
    f = fopen(path, "rb");
    if (f == NULL) return NULL;
    got = fread(at, 1u, ARENA_BYTES - used, f);
    if (ferror(f) != 0 || got == ARENA_BYTES - used) {
        (void)fclose(f);
        return NULL; /* unreadable, or too large for the buffer */
    }
    (void)fclose(f);
    used += got;
    *len = got;
    return at;
}
