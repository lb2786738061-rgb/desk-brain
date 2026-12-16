#pragma once
#include <cstddef>
#include <vector>
namespace deskbrain::visualizer {
// Spectrum-bar model (batch 7) shared by the Dynamic Island waveform
// (few bars) and the media-center visualizer (many bars). Pure functions
// over level arrays: the host supplies normalized levels (0..1 per band,
// e.g. from WASAPI loopback FFT buckets or a demo generator), core
// decides bar heights. No audio is captured here.

struct Config {
    std::size_t bars = 32;
    double attack = 0.65;    // rise speed toward a louder target, 0..1
    double decay = 0.14;     // fall speed toward a quieter target, 0..1
    double peakDecay = 0.012; // peak-cap fall per frame (height units)
    double floor = 0.02;     // minimum visible height while playing
    double ceiling = 1.0;    // maximum height
};

// Clamp one level into [0, ceiling]; NaN/inf become 0 (a bad sample
// must never poison the whole frame).
double ClampLevel(double level, double ceiling = 1.0);
// Resample an arbitrary number of input bands onto `bars` columns:
// wider input is averaged per bucket, narrower input is stretched by
// nearest bucket. Empty input or bars==0 yields zeros/empty.
std::vector<double> ResampleLevels(const std::vector<double>& levels,
                                   std::size_t bars);
// One smoothing step: fast attack up, slow decay down.
double SmoothBar(double current, double target, double attack, double decay);
// Peak cap: holds at the bar height, then falls by peakDecay per frame,
// never below the current bar.
double DecayPeak(double peak, double current, double peakDecay);

class Visualizer {
public:
    explicit Visualizer(Config config = {});
    const Config& GetConfig() const { return config_; }
    // Feed one frame of band levels; returns the bar heights to draw.
    // While paused (SetPlaying(false)) targets are zero, so bars settle
    // to the floor instead of freezing mid-air.
    const std::vector<double>& Update(const std::vector<double>& levels);
    const std::vector<double>& Heights() const { return heights_; }
    const std::vector<double>& Peaks() const { return peaks_; }
    void SetPlaying(bool playing) { playing_ = playing; }
    bool Playing() const { return playing_; }
    void Reset();
private:
    Config config_;
    std::vector<double> heights_;
    std::vector<double> peaks_;
    bool playing_ = true;
};
} // namespace deskbrain::visualizer
