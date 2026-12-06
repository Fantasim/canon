// A handler that returns: each lookup argument outside its domain signals its entry check's code and
// reads the lower bound's cell; each missing key signals E4002 and yields its type's zero, the
// function carrying on (DECISIONS 530 (D-INTLOOKUP), 531 (D-KEYREAD)).
#include "k/k.gen.h"

#include <cstdio>
#include <string>

namespace {

std::string g_codes;

void Record(std::string_view code, std::string_view /*message*/) {
    g_codes += g_codes.empty() ? "" : " ";
    g_codes += std::string(code);
}

void Show(const char* call, const std::string& value) {
    std::printf("%s = %s [%s]\n", call, value.c_str(), g_codes.c_str());
    g_codes.clear();
}

std::string Int(long long v) { return std::to_string(v); }

}  // namespace

int main() {
    using namespace lk::k;
    canon::SetEvalErrorHandler(&Record);
    Show("twice(256)", Int(Twice(256)));
    Show("twice(-1)", Int(Twice(-1)));
    Show("twice(0)", Int(Twice(0)));
    Show("twice(11)", Int(Twice(11)));
    Show("twice(10)", Int(Twice(10)));
    Show("shifted(4)", Int(Shifted(4)));
    Show("shifted(-200)", Int(Shifted(-200)));
    Show("shifted(3)", Int(Shifted(3)));
    Show("upgradeBonus(21)", Int(UpgradeBonus(21)));
    Show("grid(high, 9, true)", Int(Grid(Tier::high, 9, true)));
    Show("label(5)", std::string(Label(5)));
    Show("waitOf(-1)", Int(WaitOf(-1).count()));
    Show("tierOf(3)", std::string(ToName(TierOf(3))));
    Show("maybeOf(9)", MaybeOf(9) ? Int(*MaybeOf(9)) : "none");
    Show("noteOf(4)", Int(NoteOf(4).GetWeight()));
    Show("waitOpt(-1)", WaitOpt(-1) ? Int(WaitOpt(-1)->count()) : "none");
    Show("rateOf(2)", std::string(ToWire(RateOf(2))));
    Show("smallOpt(1)", SmallOpt(1) ? Int(SmallOpt(1)->GetN()) : "none");
    Show("least(0)", Int(Least(0)));
    Show("least(min)", Int(Least(canon::kIntMin)));
    Show("most(0)", Int(Most(0)));
    Show("most(max)", Int(Most(canon::kIntMax)));
    Show("pickOf(7)", std::string(ToWire(PickOf(7).GetRateKey())));
    Show("holdOf(2)", std::string(ToWire(HoldOf(2).GetRKey())));
    Show("got(5)", Int(got(5)));
    Show("hasKind(y)", lk::ext::HasKind("y") ? "true" : "false");
    Show("hasOpt(b)", HasOpt("b") ? "true" : "false");
    Show("hasNote(b)", HasNote("b") ? "true" : "false");
    Show("total(rare, 30)", Int(Total("rare", 30)));
    Show("bonus(nope)", Int(Bonus("nope")));
    Show("bonusPlus(nope)", Int(BonusPlus("nope")));
    Show("nameAt(nope)", "\"" + NameAt("nope") + "\"");
    Show("waitAt(nope)", Int(WaitAt("nope").count()));
    Show("ratioAt(nope)", std::to_string(RatioAt("nope")));
    Show("scaleAt(nope)", std::to_string(ScaleAt("nope")));
    Show("tierAt(nope)", std::string(ToName(TierAt("nope"))));
    Show("onAt(nope)", OnAt("nope") ? "true" : "false");
    Show("levelAt(3)", Int(LevelAt(3)));
    Show("labelAt(mid, x)", LabelAt(Tier::mid, "x"));
    Show("price(nope)", Int(detail::KMake::Item(4).Price("nope")));
    Show("smallAt(257)", Int(SmallAt(257)));
    Show("smallAt(-2)", Int(SmallAt(-2)));
    Show("smallOr(257)", Int(SmallOr(257)));
    Show("smallOr(254)", Int(SmallOr(254)));
    Show("hasSmall(257)", HasSmall(257) ? "true" : "false");
    Show("weightOr(basic)", Int(WeightOr("basic")));
    Show("tagOr(rare)", TagOr("rare"));
    Show("shadows(c)", Int(Shadows("c")));
    Show("shadowAt(d)", Int(ShadowAt("d")));
    return 0;
}
