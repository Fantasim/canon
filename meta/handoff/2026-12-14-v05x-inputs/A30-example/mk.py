"""ADR-0030 worked example: computes the string pools (deduplicated, suffix-shared, no terminator)
and the bit-packed arrays the hand-written shop/zoo example uses. Prints C initialisers."""
import struct, hashlib

def pool(strings):
    uniq = sorted(set(s.encode() for s in strings))
    rev = sorted(uniq, key=lambda b: b[::-1])
    keep = [b for i, b in enumerate(rev) if not (i + 1 < len(rev) and rev[i + 1].endswith(b))]
    keep.sort()
    data, off = bytearray(), {}
    for b in keep:
        off[b] = len(data); data += b
    for i in range(len(rev) - 1, -1, -1):
        b = rev[i]
        if b not in off:
            t = rev[i + 1]; off[b] = off[t] + len(t) - len(b)
    return bytes(data), off

def bits(span):
    return span.bit_length() if span > 0 else 0

def pack(vals, w, window=4):
    total = len(vals) * w
    buf = bytearray((total + 7) // 8 + window - 1)
    p = 0
    for v in vals:
        for b in range(w):
            if (v >> b) & 1: buf[(p + b) >> 3] |= 1 << ((p + b) & 7)
        p += w
    return buf

def arr(name, buf):
    return 'const unsigned char %s[%d] = {%s};' % (name, len(buf), ', '.join('0x%02x' % x for x in buf))

def cstr(b):
    out = ''
    for c in b:
        ch = chr(c)
        out += ch if 32 <= c < 127 and ch not in '"\\?' else ('\\%03o' % c)
    return out

zoo_strings = ['wolf', 'bear', 'Wolf', 'Bear']
zd, zo = pool(zoo_strings)
print('ZOO POOL', len(zd), '"%s"' % cstr(zd))
for s in zoo_strings: print('  zoo', s, zo[s.encode()], len(s))

shop_strings = ['common', 'fine', 'rare', 'FIRE', 'WATER', 'WIND', 'sharp', 'heavy', 'magic',
                'heal', 'buff', 'nothing', 'sword', 'shield', 'herb', 'Sword', 'Shield', 'Herb',
                'blade', 'iron', 'green', 'forest', "Rinn's General", 'Crow']
sd, so = pool(shop_strings)
print('SHOP POOL', len(sd), '"%s"' % cstr(sd))
for s in shop_strings: print('  shop', repr(s), so[s.encode()], len(s))
psz = len(sd)
wo = bits(psz)
print('pool offset width', wo)

print()
cols = [
  ('Items_name_off', [32, 26, 8], 7), ('Items_name_len', [1, 2, 0], 2), ('Items_rarity', [2, 0, 1], 2),
  ('Items_price_gold', [245, 75, 0], 8), ('Items_tags_end', [2, 2, 3], 2),
  ('Items_Tags_off', [46, 89, 71], 7), ('Items_Tags_len', [1, 0, 1], 1),
  ('Items_weights_end', [2, 2, 3], 2), ('Items_Weights_end', [2, 3, 4], 3), ('Items_Weights_Elem_v', [0, 1, 2, 8], 4),
  ('Items_effects_end', [2, 3, 3], 2), ('Items_Effects_kind', [0, 2, 1], 2),
  ('Items_stock_end', [2, 2, 3], 2), ('Items_Stock_key', [0, 2, 1], 2), ('Items_Stock_value', [2, 0, 11], 4),
  ('Items_flags', [3, 2, 0], 2), ('Items_sellTo', [1, 2, 0], 2),
  ('ItemIdCodes', [0, 1, 10], 4), ('ItemIdSlots', [0, 1, 3, 3, 3, 3, 3, 3, 3, 3, 2], 2),
  ('Shop_prices_end', [2], 2), ('Shop_Prices_gold', [0, 150], 8),
  ('PriceOf', [0, 1, 2, 10, 11, 12, 20, 21, 22], 5), ('Bulk', [0, 30, 80, 150], 8),
  ('Monsters_name_off', [4, 0], 5), ('Monsters_hp', [0, 90], 7),
]
for n, v, w in cols:
    print(n, 'w=%d' % w, arr('x', pack(v, w)).split('=', 1)[1])
for nm in ['zoo.monsters', 'zoo.MonsterId', 'shop.items', 'shop.ItemId', 'shop.shop', 'shop.wildlife', 'shop.priceOf', 'shop.bulk']:
    print(nm, hashlib.sha256(nm.encode()).hexdigest()[:16])
print('float 0.9f', struct.unpack('<f', struct.pack('<f', 0.9))[0].hex(), '0.5f', (0.5).hex(), '0.75f', (0.75).hex())
