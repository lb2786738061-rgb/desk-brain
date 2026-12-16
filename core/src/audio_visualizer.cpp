#include "deskbrain/audio_visualizer.h"
#include <algorithm>
#include <cmath>
namespace deskbrain::visualizer {
namespace {
double FiniteOr(double value, double fallback) {
    return std::isfinite(value) ? value : fallback;
}
} // namespace

double ClampLevel(double level, double ceiling) {
    if (!std::isfinite(level)) return 0;
    return std::clamp(level, 0.0, std::max(0.0, FiniteOr(ceiling, 1.0)));
}
std::vector<double> ResampleLevels(const std::vector<double>& levels,
                                   std::size_t bars) {
    std::vector<double> out(bars, 0.0);
    if (bars == 0 || levels.empty()) return out;
    for (std::size_t bar = 0; bar < bars; ++bar) {
        // Bucket [begin, end) of input bands for this column; when the
        // input is narrower than the output the bucket may be empty, in
        // which case the nearest band is reused (stretch).
        const std::size_t begin = bar * levels.size() / bars;
        std::size_t end = (bar + 1) * levels.size() / bars;
        if (end <= begin) end = begin + 1;
        double sum = 0;
        for (std::size_t i = begin; i < end && i < levels.size(); ++i)
            sum += ClampLevel(levels[i]);
        out[bar] = sum / static_cast<double>(std::min(end, levels.size()) - begin);
    }
    return out;
}
double SmoothBar(double current, double target, double attack, double decay) {
    current = FiniteOr(current, 0);
    target = FiniteOr(target, 0);
    const double rate = std::clamp(target > current ? attack : decay, 0.0, 1.0);
    return current + (target - current) * rate;
}
double DecayPeak(double peak, double current, double peakDecay) {
    peak = FiniteOr(peak, 0);
    current = FiniteOr(current, 0);
    return std::max(current, peak - std::max(0.0, FiniteOr(peakDecay, 0)));
}

Visualizer::Visualizer(Config config) : config_(config) {
    if (config_.bars == 0) config_.bars = 1;
    config_.attack = std::clamp(FiniteOr(config_.attack, 0.65), 0.0, 1.0);
    config_.decay = std::clamp(FiniteOr(config_.decay, 0.14), 0.0, 1.0);
    config_.peakDecay = std::max(0.0, FiniteOr(config_.peakDecay, 0.012));
    config_.ceiling = std::max(0.0, FiniteOr(config_.ceiling, 1.0));
    config_.floor = std::clamp(FiniteOr(config_.floor, 0.02), 0.0, config_.ceiling);
    Reset();
}
const std::vector<double>& Visualizer::Update(
    const std::vector<double>& levels) {
    const auto targets = playing_
                             ? ResampleLevels(levels, config_.bars)
                             : std::vector<double>(config_.bars, 0.0);
    for (std::size_t i = 0; i < config_.bars; ++i) {
        double target = ClampLevel(targets[i], config_.ceiling);
        if (playing_) target = std::max(target, config_.floor);
        heights_[i] = std::clamp(
            SmoothBar(heights_[i], target, config_.attack, config_.decay),
            0.0, config_.ceiling);
        peaks_[i] = std::clamp(DecayPeak(peaks_[i], heights_[i],
                                         config_.peakDecay),
                               0.0, config_.ceiling);
    }
    return heights_;
}
void Visualizer::Reset() {
    heights_.assign(config_.bars, 0.0);
    peaks_.assign(config_.bars, 0.0);
}
} // namespace deskbrain::visualizer
