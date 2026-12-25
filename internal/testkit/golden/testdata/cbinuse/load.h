/* Where the program gets a .cbin file's bytes. One of two files implements it: load_file.c reads <name>.cbin, and
 * a generated file links the bytes into the program as constant arrays (the ROM case). The rest of the program does
 * not change. */
#ifndef LOAD_H
#define LOAD_H

#include <stddef.h>
#include <stdint.h>

/* The bytes of <name>.cbin, which stay alive and unchanged for the whole run, or NULL. A reader keeps pointers into
 * them, so they are never freed or rewritten while a container is in use (CBR-05). */
const uint8_t *load(const char *name, size_t *len);

#endif
