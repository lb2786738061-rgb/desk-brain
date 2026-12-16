#pragma once
#include "deskbrain/widget_layout.h"
#include <optional>
#include <string>
#include <vector>
namespace deskbrain::plugins {
// Widget plugin registry: manifest validation, permission gating and
// instance/layout binding. Pure logic; the Windows widget host owns HWNDs,
// WebView2 instances and the actual message bridge transport.
// See docs/PLUGIN_SDK.md for the package format this validates.
struct Version {
    int major = 0, minor = 0, patch = 0;
};
std::optional<Version> ParseVersion(const std::string& value); // "1.2.3"
int CompareVersion(const Version& a, const Version& b);        // -1/0/1
bool VersionAtLeast(const Version& value, const Version& minimum);

// Default is zero permissions. Every capability beyond reading the theme,
// public settings and the clock must be declared in the manifest, shown at
// install time, and is enforced again on every bridge message.
enum class Permission { Network, Storage, SystemInfo, MediaControl };
std::optional<Permission> ParsePermission(const std::string& value);
std::string ToString(Permission permission);
std::vector<Permission> AllPermissions();

struct SizeTier {
    std::string name; // small | medium | large | wide
    int w = 2, h = 2; // grid cells (see widgets::Grid)
};
std::optional<SizeTier> ParseSizeTier(const std::string& name);

struct Manifest {
    std::string id;           // reverse-domain, e.g. com.example.clock
    std::string name;
    std::string version;      // semver "1.0.0"
    std::string author;
    std::string entry = "index.html"; // package-relative, no ".."
    std::string minDeskBrain = "0.4.0";
    std::string description;
    std::vector<SizeTier> sizes;
    std::vector<Permission> permissions;
};
bool IsValidPluginId(const std::string& id);
// Human-readable problems; empty means the manifest may be installed.
std::vector<std::string> ValidateManifest(const Manifest& manifest,
                                          const Version& hostVersion);

enum class Source { Builtin, ThirdParty };
struct RegisteredPlugin {
    Manifest manifest;
    Source source = Source::ThirdParty;
    bool enabled = true;
};
enum class RegisterResult { Ok, Invalid, Duplicate, HostTooOld };

struct Instance {
    std::string instanceId; // "<pluginId>#<n>", unique per placement
    std::string pluginId;
    widgets::Placement placement; // placement.widgetId == instanceId
};

class Registry {
public:
    explicit Registry(Version hostVersion) : hostVersion_(hostVersion) {}
    RegisterResult Register(const Manifest& manifest, Source source);
    bool Unregister(const std::string& pluginId); // also drops its instances
    bool SetEnabled(const std::string& pluginId, bool enabled);
    const RegisteredPlugin* Find(const std::string& pluginId) const;
    std::vector<const RegisteredPlugin*> List() const;
    std::size_t Size() const { return plugins_.size(); }
    // Runtime permission gate: declared in manifest AND plugin enabled.
    bool CanUse(const std::string& pluginId, Permission permission) const;
    // Message-bridge gate. Known methods map to a required permission
    // (theme.get / settings.get / system.now need none); unknown methods
    // are always denied so new host APIs fail closed for old plugins.
    bool CanCallBridge(const std::string& pluginId,
                       const std::string& method) const;
    // Place a new instance on the grid at the plugin's first size tier.
    std::optional<Instance> CreateInstance(const std::string& pluginId,
                                           const widgets::Grid& grid,
                                           const std::vector<widgets::Placement>& occupied);
    bool RemoveInstance(const std::string& instanceId);
    std::vector<Instance> Instances() const { return instances_; }
    // Per-instance storage isolation key. Two instances of one plugin (and
    // different plugins) can never address each other's data.
    static std::string StorageKey(const std::string& instanceId,
                                  const std::string& key);
private:
    Version hostVersion_;
    std::vector<RegisteredPlugin> plugins_;
    std::vector<Instance> instances_;
    int nextInstance_ = 1;
};
} // namespace deskbrain::plugins
