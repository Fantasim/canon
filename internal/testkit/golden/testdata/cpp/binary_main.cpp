// Driver for TestExamplesCppDataDriver (ADR-0028 §10.2, A7): the acceptance package's generated C++
// binary reader (examples/features/binary, data mode) read through its own API. It checks what a
// dump cannot: that Find(k) returns the address At(i) returns, across calls and after other rows
// were read (finding 401); that Get(id) and FindByCode reach every member of the coded table; and
// that Open keeps no byte of its buffer (the buffer is overwritten with 0xFF, then freed, before
// the walk, which must equal the walk made before). Field equality with binwire is §9's
// TestBinaryVerdicts, never a JSON loader.
#include <chrono>
#include <cstdint>
#include <cstdio>
#include <cstring>
#include <fstream>
#include <iterator>
#include <memory>
#include <optional>
#include <sstream>
#include <type_traits>
#include <string>
#include <vector>

#include "binary/binary.gen.h"
#include "ids/ids.gen.h"

namespace b = features::binary;
namespace ids = features::binary::ids;

static int failures = 0;

static void Fail(const std::string& what) {
    std::printf("FAIL %s\n", what.c_str());
    ++failures;
}

static void Expect(bool ok, const std::string& what) {
    if (!ok) Fail(what);
}

static std::vector<unsigned char> ReadFile(const std::string& dir, const char* name) {
    std::ifstream in(dir + "/" + name + ".cbin", std::ios::binary);
    return std::vector<unsigned char>(std::istreambuf_iterator<char>(in), std::istreambuf_iterator<char>());
}

// Put appends a value to a walk, one overload per kind of getter the package has.
// Declared first: the container templates below call them.
static void Put(std::ostringstream& os, const b::Probe& p);
static void Put(std::ostringstream& os, const b::Part& p);
static void Put(std::ostringstream& os, const b::Effect& e);
static void Put(std::ostringstream& os, const b::Param& p);
static void Put(std::ostringstream& os, const b::Lesson& l);
static void Put(std::ostringstream& os, const b::Node& n);
template <class T>
static std::enable_if_t<std::is_integral_v<T> && !std::is_same_v<T, bool>> Put(std::ostringstream& os, T v) { os << +v << ' '; }
static void Put(std::ostringstream& os, bool v) { os << (v ? "true " : "false "); }
static void Put(std::ostringstream& os, double v) { char t[64]; std::snprintf(t, sizeof t, "%a ", v); os << t; }
static void Put(std::ostringstream& os, float v) { Put(os, static_cast<double>(v)); }
static void Put(std::ostringstream& os, const std::string& v) { os << v.size() << ':' << v << ' '; }
static void Put(std::ostringstream& os, const std::string* v) { if (v) Put(os, *v); else os << "none "; }
static void Put(std::ostringstream& os, std::chrono::milliseconds v) { Put(os, static_cast<int64_t>(v.count())); }
template <class E>
static std::enable_if_t<std::is_enum_v<E>> Put(std::ostringstream& os, E v) { Put(os, static_cast<int64_t>(v)); }
template <class T>
static void Put(std::ostringstream& os, const std::optional<T>& v) { if (v) Put(os, *v); else os << "none "; }
template <class T>
static void Put(std::ostringstream& os, const std::vector<T>& v) {
    os << '[' << v.size() << ' ';
    for (const T& x : v) Put(os, x);
    os << "] ";
}
static void Put(std::ostringstream& os, const std::vector<bool>& v) {
    os << '[' << v.size() << ' ';
    for (const bool x : v) Put(os, x);
    os << "] ";
}
template <class K, class V>
static void Put(std::ostringstream& os, const canon::FlatMap<K, V>& m) {
    os << '{';
    for (const auto& e : m) { Put(os, e.first); Put(os, e.second); }
    os << "} ";
}
static void Put(std::ostringstream& os, const b::Probe& p) { Put(os, static_cast<int64_t>(p.GetN())); }
static void Put(std::ostringstream& os, const b::Part& p) { Put(os, p.GetName()); Put(os, static_cast<int64_t>(p.GetCount())); }
static void Put(std::ostringstream& os, const b::Effect& e) {
    Put(os, static_cast<int64_t>(e.GetKind()));
    if (const b::EffectHeal* h = e.AsHeal()) { Put(os, h->GetAmount()); Put(os, h->GetOver()); }
    if (const b::EffectBuff* f = e.AsBuff()) { Put(os, f->GetStat()); Put(os, f->GetFactor()); }
}
static void Put(std::ostringstream& os, const b::Param& p) { Put(os, p.AsCount()); Put(os, p.AsName()); }
static void Put(std::ostringstream& os, const b::Lesson& l) { Put(os, l.AsText()); Put(os, l.AsSound()); }
static void Put(std::ostringstream& os, const b::Row& r) {
    Put(os, r.GetN()); Put(os, r.GetLabel()); Put(os, r.GetSmall()); Put(os, r.GetWide()); Put(os, r.GetOpt());
    Put(os, r.GetText()); Put(os, r.GetHalf()); Put(os, r.GetGrade());
}
static void Put(std::ostringstream& os, const b::Cap& c) { Put(os, c.GetK()); Put(os, c.GetV()); }
static void Put(std::ostringstream& os, const b::Level& l) { Put(os, l.GetN()); Put(os, l.GetName()); }
static void Put(std::ostringstream& os, const b::Node& n) { Put(os, n.GetLabel()); Put(os, n.GetKids()); }
static void Put(std::ostringstream& os, const b::Item& i) {
    Put(os, i.GetId()); Put(os, i.GetRetired()); Put(os, i.GetTitle()); Put(os, i.GetRarity()); Put(os, i.GetGrade());
    Put(os, i.GetLevel()); Put(os, i.GetNote()); Put(os, i.GetWeight()); Put(os, i.GetAlias()); Put(os, i.GetIcon());
    Put(os, i.GetTag()); Put(os, i.GetCode()); Put(os, i.GetFlags()); Put(os, i.GetSlots()); Put(os, i.GetCounts());
    Put(os, i.GetScores()); Put(os, i.GetTags()); Put(os, i.GetParts()); Put(os, i.GetPerms()); Put(os, i.GetByName());
    Put(os, i.GetByDelta()); Put(os, i.GetByRarity()); Put(os, i.GetByItem()); Put(os, i.GetEffect());
    if (i.GetAlt()) Put(os, *i.GetAlt()); else os << "none ";
    Put(os, i.GetShape());
    if (i.GetParam()) Put(os, *i.GetParam()); else os << "none ";
    Put(os, i.GetBadgeKey()); Put(os, i.GetLesson()); Put(os, i.GetNextKey()); Put(os, i.GetStageKey()); Put(os, i.IsRare());
    if (i.GetNext()) Put(os, i.GetNext()->GetId());
}
static void Put(std::ostringstream& os, const b::Scalars& s) {
    Put(os, s.GetBools()); Put(os, s.GetI8()); Put(os, s.GetU8()); Put(os, s.GetI16()); Put(os, s.GetU16());
    Put(os, s.GetI32()); Put(os, s.GetU32()); Put(os, s.GetInts()); Put(os, s.GetU64()); Put(os, s.GetFloats());
    Put(os, s.GetFloats32()); Put(os, s.GetDurations()); Put(os, s.GetStrings()); Put(os, s.GetWide());
    Put(os, s.GetRarity()); Put(os, s.GetRarityName());
}
template <class T>
static void Put(std::ostringstream& os, const std::shared_ptr<const T>& table);
template <class T, class = decltype(std::declval<const T&>().All())>
static void PutAll(std::ostringstream& os, const T& table) {
    os << '[' << table.Len() << ' ';
    for (const auto& row : table.All()) Put(os, row);
    os << "] ";
}
static void Put(std::ostringstream& os, const b::Big& t) { PutAll(os, t); }
static void Put(std::ostringstream& os, const b::Capped& t) { PutAll(os, t); }
static void Put(std::ostringstream& os, const b::Levels& t) { PutAll(os, t); }
static void Put(std::ostringstream& os, const b::Items& t) { PutAll(os, t); }
template <class T>
static void Put(std::ostringstream& os, const std::shared_ptr<const T>& table) { Put(os, *table); }

template <class T>
static std::string Walk(const std::shared_ptr<const T>& v) {
    std::ostringstream os;
    Put(os, *v);
    return os.str();
}

// Open reads dir/<name>.cbin, overwrites the buffer with 0xFF and frees it, and checks the walk of
// the value is the walk made before (Open keeps no byte of its buffer).
template <class T>
static std::shared_ptr<const T> OpenFreed(const std::string& dir, const char* name) {
    auto buf = std::make_unique<std::vector<unsigned char>>(ReadFile(dir, name));
    std::string error;
    auto v = T::Open(buf->data(), buf->size(), error);
    if (!v) { Fail(std::string(name) + ": " + error); return nullptr; }
    const std::string before = Walk(v);
    std::memset(buf->data(), 0xFF, buf->size());
    buf.reset();
    Expect(Walk(v) == before, std::string(name) + ": the walk changed after the buffer was overwritten and freed");
    return v;
}

// CheckFind: Find(key of row i) is &At(i), again on a second call and after the other rows were read.
template <class T, class Key>
static void CheckFind(const T& t, const char* name, Key (*key)(const typename std::decay_t<decltype(t.At(0))>&)) {
    std::vector<const void*> first;
    for (size_t i = 0; i < t.Len(); ++i) {
        const auto* row = t.Find(key(t.At(i)));
        Expect(row == &t.At(i), std::string(name) + ": Find is not At at row " + std::to_string(i));
        first.push_back(row);
    }
    for (size_t i = 0; i < t.Len(); ++i) {
        std::ostringstream os;
        Put(os, t.At((i + 1) % t.Len()));
        Expect(t.Find(key(t.At(i))) == first[i] && &t.At(i) == first[i], std::string(name) + ": row " + std::to_string(i) + " moved");
    }
}

static std::string ItemKey(const b::Item& i) { return i.GetId(); }

static void CheckIds() {
    const ids::Badges& badges = ids::GetBadges();
    size_t members = 0;
    for (const ids::BadgeId id : ids::kBadgeIdMembers) {
        ++members;
        const ids::Badge& row = badges.Get(id);
        Expect(row.GetId() == id, "Get(id) returned another row");
        const ids::Badge* byCode = badges.FindByCode(row.GetCode());
        Expect(byCode == &row, "FindByCode(code) is not Get(id)");
        const std::optional<ids::BadgeId> back = ids::BadgeIdFromCode(row.GetCode());
        Expect(back && *back == id, "BadgeIdFromCode(code) is not the id");
        Expect(badges.Find(ids::ToWire(id)) == &row, "Find(key) is not Get(id)");
    }
    Expect(members == badges.Len(), "the members and the rows differ in count");
    for (const uint16_t code : {0, 4, 6, 8, 65534}) Expect(badges.FindByCode(code) == nullptr, "FindByCode found a code no member holds");
    Expect(ids::IsRetired(ids::BadgeId::legacy) && !ids::IsRetired(ids::BadgeId::champion), "legacy is the retired entry");
}

int main(int argc, char** argv) {
    if (argc < 2) { std::printf("usage: binary_main <data dir>\n"); return 2; }
    const std::string dir = argv[1];
    const auto big = OpenFreed<b::Big>(dir, "big");
    const auto capped = OpenFreed<b::Capped>(dir, "capped");
    const auto items = OpenFreed<b::Items>(dir, "items");
    const auto levels = OpenFreed<b::Levels>(dir, "levels");
    const auto scalars = OpenFreed<b::Scalars>(dir, "scalars");
    const auto tree = OpenFreed<b::Node>(dir, "tree");
    if (!big || !capped || !items || !levels || !scalars || !tree) { std::printf("failures: %d\n", failures); return 1; }
    Expect(big->Len() == 3 * 256 + 17, "big holds three full chunks and a partial one");
    CheckFind<b::Big, int64_t>(*big, "big", [](const b::Row& r) { return r.GetN(); });
    CheckFind<b::Capped, int64_t>(*capped, "capped", [](const b::Cap& r) { return r.GetK(); });
    CheckFind<b::Levels, int64_t>(*levels, "levels", [](const b::Level& r) { return r.GetN(); });
    CheckFind<b::Items, std::string>(*items, "items", ItemKey);
    Expect(big->Find(static_cast<int64_t>(big->Len())) == nullptr, "Find found a key no row holds");
    const b::Item* sword = items->Find("sword");
    Expect(sword != nullptr && sword->GetBadgeKey() == ids::BadgeId::champion, "sword's badge is champion");
    const b::Item* lost = items->Find("lost");
    Expect(lost != nullptr && lost->GetRetired(), "lost is a retired entry");
    CheckIds();
    std::printf("failures: %d\n", failures);
    return failures == 0 ? 0 : 1;
}
