// Reads each argument, <kind>[:<locale>]=<path>, with the generated C++ types-mode decoders of
// demo.shop and demo.nest (CODEGEN.md §5.13), each a record holding a data file's rows or value,
// through Parse, which reads the text with canon::json::ParseTextFile: "shelves" a file as a
// ShelfRows, "reload" a directory's items.json as an ItemRows then its config.json as a
// ConfigDoc, "nested" a file as a demo::nest::HolderDoc. A <locale> is set for the read only and
// must use ',' for the decimal point (the decoders ignore the process locale: log-2026-09-24 A1
// C++ Float32). Prints one line per argument: the first decoder error, or a canonical dump of
// the decoded Int/Float/Float32 fields (every one, optionals included), so the Go and C++
// decoders are compared on values, not only on refusals (log-2026-09-24 loader parity,
// ADR-0028 §6). The C++ twin of strict_main.go.
#include "nest.gen.h"
#include "shop.gen.h"

#include <clocale>
#include <cmath>
#include <cstdint>
#include <cstdio>
#include <cstring>
#include <fstream>
#include <iterator>
#include <optional>
#include <string>

namespace {

// A signed, fixed-precision token distinguishing -0 from +0 ("+12.5", "-0"): the sign bit,
// then the magnitude at `precision` significant digits (log-2026-09-24 loader parity).
std::string SignedFloat(double v, int precision) {
    char buf[64];
    std::snprintf(buf, sizeof buf, "%s%.*g", std::signbit(v) ? "-" : "+", precision, std::fabs(v));
    return buf;
}

// "none" for an absent optional, else Int decimal or SignedFloat (log-2026-09-24 loader parity).
std::string OptInt(std::optional<int64_t> v) { return v ? std::to_string(*v) : "none"; }
std::string OptFloat(std::optional<double> v, int precision) { return v ? SignedFloat(*v, precision) : "none"; }

// A Float32's bits in hex ("3f800001"): exact, whatever the locale.
std::string Bits(float f) {
    uint32_t u = 0;
    std::memcpy(&u, &f, sizeof u);
    char buf[16];
    std::snprintf(buf, sizeof buf, "%08x", static_cast<unsigned>(u));
    return buf;
}

std::string DumpShelves(const canon::KeyedList<std::string, demo::shop::Shelf>& rows) {
    std::string out;
    for (size_t i = 0; i < rows.Len(); ++i) {
        const demo::shop::Shelf& r = rows.At(i);
        if (i > 0) out += ' ';
        out += r.GetId() + ":slots=" + std::to_string(r.GetSlots()) + ",delete=" + std::to_string(r.GetDelete()) +
               ",i=" + std::to_string(r.GetI());
    }
    return out;
}

// Every row, label:code=,…: a list element has no id.
std::string DumpItems(const std::vector<demo::shop::Item>& rows) {
    std::string out;
    for (size_t i = 0; i < rows.size(); ++i) {
        const demo::shop::Item& r = rows[i];
        if (i > 0) out += ' ';
        out += r.GetLabel() + ":code=" + std::to_string(r.GetCode()) + ",price=" + SignedFloat(r.GetPrice(), 17) +
               ",weight=" + SignedFloat(r.GetWeight(), 9) + ",bonus=" + OptInt(r.GetBonus()) +
               ",legacyMax=" + std::to_string(r.GetLegacyMax());
    }
    return out;
}

std::string DumpConfig(const demo::shop::Config& c) { return "config:scale=" + OptFloat(c.GetScale(), 17); }

// A nested table's rows in order, "id:n" and an "r" after a retired one.
std::string DumpDrawers(const canon::KeyedList<std::string, demo::nest::Drawer>& rows) {
    std::string out;
    for (size_t i = 0; i < rows.Len(); ++i) {
        const demo::nest::Drawer& r = rows.At(i);
        if (i > 0) out += ',';
        out += r.GetId() + ":" + std::to_string(r.GetN()) + (r.GetRetired() ? "r" : "");
    }
    return out;
}

// Every Float32 of demo.nest's Holder, as Bits: f32s, "a.b", path a.b, shape's circle r.
std::string DumpHolder(const demo::nest::Holder& h) {
    std::string out = "f32s=";
    for (size_t i = 0; i < h.GetF32S().size(); ++i) {
        if (i > 0) out += ',';
        out += Bits(h.GetF32S()[i]);
    }
    const demo::nest::ShapeCircle* circle = h.GetShape().AsCircle();
    out += " drawers=" + DumpDrawers(h.GetDrawers()) + " spare=";
    if (const auto* spare = h.GetSpare()) out += DumpDrawers(*spare);
    else out += "none";
    out += " fav=" + h.GetFavKey();
    return out + " a.b=" + Bits(h.GetDotted()) + " a/b=" + Bits(h.GetDeep()) +
           " shape.r=" + (circle != nullptr ? Bits(circle->GetR()) : std::string("none"));
}

// The bytes of the file at path; false when it cannot be read.
bool ReadText(const std::string& path, std::string& text) {
    std::ifstream in(path, std::ios::binary);
    if (!in) return false;
    text.assign(std::istreambuf_iterator<char>(in), std::istreambuf_iterator<char>());
    return true;
}

// T::Parse of the file at path; none, with error set, when it fails.
template <class T>
std::optional<T> Decode(const std::string& path, std::string& error) {
    std::string text;
    if (!ReadText(path, text)) {
        error = "cannot read " + path;
        return std::nullopt;
    }
    return T::Parse(text, error);
}

// Decodes `path` as `kind`, then puts the "C" locale back before dumping: the dump or the error.
std::string Load(const std::string& kind, const std::string& path) {
    std::string error;
    if (kind == "shelves") {
        const auto s = Decode<demo::shop::ShelfRows>(path, error);
        std::setlocale(LC_ALL, "C");
        return s ? DumpShelves(s->GetRows()) : error;
    }
    if (kind == "reload") {
        const auto items = Decode<demo::shop::ItemRows>(path + "/items.json", error);
        const auto config = items ? Decode<demo::shop::ConfigDoc>(path + "/config.json", error) : std::nullopt;
        std::setlocale(LC_ALL, "C");
        return config ? DumpItems(items->GetRows()) + " " + DumpConfig(config->GetValue()) : error;
    }
    const auto h = Decode<demo::nest::HolderDoc>(path, error);
    std::setlocale(LC_ALL, "C");
    return h ? DumpHolder(h->GetValue()) : error;
}

}  // namespace

int main(int argc, char** argv) {
    for (int i = 1; i < argc; ++i) {
        const std::string arg = argv[i];
        const size_t eq = arg.find('=');
        if (eq == std::string::npos) return 100;
        std::string kind = arg.substr(0, eq), locale;
        if (const size_t colon = kind.find(':'); colon != std::string::npos) {
            locale = kind.substr(colon + 1);
            kind.resize(colon);
        }
        if (kind != "shelves" && kind != "reload" && kind != "nested") return 100;
        if (!locale.empty() && (std::setlocale(LC_ALL, locale.c_str()) == nullptr ||
                                std::strcmp(std::localeconv()->decimal_point, ",") != 0)) {
            std::printf("cannot set a ',' locale %s\n", locale.c_str());
            continue;
        }
        std::printf("%s\n", Load(kind, arg.substr(eq + 1)).c_str());
    }
    return 0;
}
