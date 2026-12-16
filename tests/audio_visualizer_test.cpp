#include "deskbrain/audio_visualizer.h"
#include "test_framework.h"
#include <cmath>
#include <limits>
using namespace deskbrain::visualizer;
static bool Near(double a, double b) { return std::abs(a - b) < 1e-9; }
int main() {
    // Level clamping, including poison samples.
    CHECK(ClampLevel(0.5) == 0.5);
    CHECK(ClampLevel(2) == 1 && ClampLevel(-1) == 0);
    CHECK(ClampLevel(std::numeric_limits<double>::quiet_NaN()) == 0);
    CHECK(ClampLevel(std::numeric_limits<double>::infinity()) == 0);
    CHECK(ClampLevel(0.9, 0.8) == 0.8);

    // Resampling: average down, stretch up, empty in -> zeros out.
    const auto down = ResampleLevels({1, 0, 0.5, 0.5}, 2);
    CHECK(down.size() == 2 && Near(down[0], 0.5) && Near(down[1], 0.5));
    const auto up = ResampleLevels({1, 0}, 4);
    CHECK(up.size() == 4 && up[0] == 1 && up[1] == 1 && up[2] == 0 && up[3] == 0);
    const auto same = ResampleLevels({0.1, 0.2, 0.3}, 3);
    CHECK(Near(same[0], 0.1) && Near(same[2], 0.3));
    const auto empty = ResampleLevels({}, 4);
    CHECK(empty.size() == 4 && empty[0] == 0 && empty[3] == 0);
    CHECK(ResampleLevels({1, 1}, 0).empty());

    // Smoothing: attack faster than decay.
    CHECK(Near(SmoothBar(0, 1, 0.65, 0.14), 0.65));
    CHECK(Near(SmoothBar(1, 0, 0.65, 0.14), 0.86));
    CHECK(SmoothBar(0.5, 0.5, 0.65, 0.14) == 0.5);
    CHECK(SmoothBar(0, 1, 2, 0) == 1); // rates clamp to 1

    // Peak cap: holds, decays, never below the bar.
    CHECK(DecayPeak(1, 0.2, 0.012) > 0.98 && DecayPeak(1, 0.2, 0.012) < 1);
    CHECK(DecayPeak(0.3, 0.5, 0.012) == 0.5);
    CHECK(DecayPeak(0.1, 0, 1) == 0);

    // Full visualizer: rises toward target, peak tracks, silence decays.
    Config config;
    config.bars = 4;
    Visualizer viz(config);
    CHECK(viz.Heights().size() == 4 && viz.Heights()[0] == 0);
    viz.Update({1, 1, 1, 1});
    CHECK(Near(viz.Heights()[0], 0.65));
    CHECK(Near(viz.Peaks()[0], 0.65));
    for (int i = 0; i < 30; ++i) viz.Update({1, 1, 1, 1});
    CHECK(viz.Heights()[0] > 0.99 && viz.Heights()[0] <= 1);
    const double peakBefore = viz.Peaks()[0];
    viz.Update({0, 0, 0, 0});
    CHECK(viz.Heights()[0] < peakBefore);          // bar falls fast
    CHECK(viz.Peaks()[0] < peakBefore);            // cap falls slowly
    CHECK(viz.Peaks()[0] > viz.Heights()[0]);      // cap stays above bar
    for (int i = 0; i < 200; ++i) viz.Update({0, 0, 0, 0});
    CHECK(Near(viz.Heights()[0], config.floor));   // settles at floor
    CHECK(viz.Peaks()[0] >= viz.Heights()[0]);

    // Paused: bars settle to zero (no floor), resume restores floor.
    viz.SetPlaying(false);
    for (int i = 0; i < 200; ++i) viz.Update({1, 1, 1, 1});
    CHECK(viz.Heights()[0] < 0.001);
    viz.SetPlaying(true);
    for (int i = 0; i < 200; ++i) viz.Update({0, 0, 0, 0});
    CHECK(Near(viz.Heights()[0], config.floor));

    // Island-sized config (4 bars) and reset.
    viz.Reset();
    CHECK(viz.Heights()[0] == 0 && viz.Peaks()[0] == 0);
    Config island;
    island.bars = 4;
    Visualizer islandViz(island);
    islandViz.Update({0.2, 0.9}); // fewer bands than bars: stretched
    CHECK(islandViz.Heights().size() == 4);
    CHECK(islandViz.Heights()[2] > islandViz.Heights()[0]);

    // Degenerate config is sanitised, not crashed on.
    Config broken;
    broken.bars = 0; broken.attack = -5; broken.ceiling = 0;
    Visualizer safe(broken);
    CHECK(safe.Heights().size() == 1);
    safe.Update({1});
    CHECK(safe.Heights()[0] == 0);
    return dbtest::Report("audio_visualizer");
}
