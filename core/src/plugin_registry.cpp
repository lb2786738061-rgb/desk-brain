#include "deskbrain/plugin_registry.h"
#include <algorithm>
#include <cctype>
namespace deskbrain::plugins {
namespace {
bool AllDigits(const std::string& s) {
    return !s.empty() && std::all_of(s.begin(), s.end(),
        [](unsigned char c) { return std::isdigit(c); });
}
bool SegmentOk(const std::string& s) {
    if (s.empty() || s.front() == '-' || s.back() == '-') return false;
    return std::all_of(s.begin(), s.end(), [](unsigned char c) {
        return std::islower(c) || std::isdigit(c) || c == '-';
    });
}
} // namespace
std::optional<Version> ParseVersion(const std::string& value) {
    std::vector<std::string> parts;
    std::size_t begin = 0;
    while (begin <= value.size()) {
        const auto dot = value.find('.', begin);
        parts.push_back(value.substr(begin, dot == std::string::npos
                                                ? std::string::npos : dot - begin));
        if (dot == std::string::npos) break;
        begin = dot + 1;
    }
    if (parts.size() != 3) return std::nullopt;
    Version v;
    int* fields[3] = {&v.major, &v.minor, &v.patch};
    for (int i = 0; i < 3; ++i) {
        if (!AllDigits(parts[i]) || parts[i].size() > 6) return std::nullopt;
        *fields[i] = std::stoi(parts[i]);
    }
    return v;
}
int CompareVersion(const Version& a, const Version& b) {
    if (a.major != b.major) return a.major < b.major ? -1 : 1;
    if (a.minor != b.minor) return a.minor < b.minor ? -1 : 1;
    if (a.patch != b.patch) return a.patch < b.patch ? -1 : 1;
    return 0;
}
bool VersionAtLeast(const Version& value, const Version& minimum) {
    return CompareVersion(value, minimum) >= 0;
}
std::optional<Permission> ParsePermission(const std::string& value) {
    if (value == "network") return Permission::Network;
    if (value == "storage") return Permission::Storage;
    if (value == "system-info") return Permission::SystemInfo;
    if (value == "media-control") return Permission::MediaControl;
    return std::nullopt;
}
std::string ToString(Permission permission) {
    switch (permission) {
        case Permission::Network: return "network";
        case Permission::Storage: return "storage";
        case Permission::SystemInfo: return "system-info";
        case Permission::MediaControl: return "media-control";
    }
    return "";
}
std::vector<Permission> AllPermissions() {
    return {Permission::Network, Permission::Storage, Permission::SystemInfo,
            Permission::MediaControl};
}
std::optional<SizeTier> ParseSizeTier(const std::string& name) {
    if (name == "small") return SizeTier{"small", 2, 2};
    if (name == "medium") return SizeTier{"medium", 4, 2};
    if (name == "large") return SizeTier{"large", 4, 4};
    if (name == "wide") return SizeTier{"wide", 6, 2};
    return std::nullopt;
}
bool IsValidPluginId(const std::string& id) {
    if (id.size() < 5 || id.size() > 128) return false;
    int segments = 0;
    std::size_t begin = 0;
    while (begin <= id.size()) {
        const auto dot = id.find('.', begin);
        const auto segment = id.substr(begin, dot == std::string::npos
                                                  ? std::string::npos : dot - begin);
        if (!SegmentOk(segment)) return false;
        ++segments;
        if (dot == std::string::npos) break;
        begin = dot + 1;
    }
    return segments >= 3; // reverse-domain needs at least tld.org.name
}
std::vector<std::string> ValidateManifest(const Manifest& m,
                                          const Version& hostVersion) {
    std::vector<std::string> errors;
    if (!IsValidPluginId(m.id)) errors.push_back("id must be reverse-domain");
    if (m.name.empty()) errors.push_back("name is required");
    if (!ParseVersion(m.version)) errors.push_back("version must be semver");
    if (m.author.empty()) errors.push_back("author is required");
    if (m.entry.empty() || m.entry.front() == '/' ||
        m.entry.find("..") != std::string::npos ||
        m.entry.find(':') != std::string::npos ||
        m.entry.find('\\') != std::string::npos)
        errors.push_back("entry must be a package-relative path");
    const auto minimum = ParseVersion(m.minDeskBrain);
    if (!minimum) errors.push_back("minDeskBrain must be semver");
    else if (!VersionAtLeast(hostVersion, *minimum))
        errors.push_back("requires a newer DeskBrain");
    if (m.sizes.empty()) errors.push_back("at least one size tier is required");
    for (const auto& size : m.sizes)
        if (!ParseSizeTier(size.name) || size.w <= 0 || size.h <= 0)
            errors.push_back("unknown size tier: " + size.name);
    std::vector<Permission> seen;
    for (const auto permission : m.permissions) {
        if (std::find(seen.begin(), seen.end(), permission) != seen.end())
            errors.push_back("duplicate permission: " + ToString(permission));
        seen.push_back(permission);
    }
    return errors;
}
RegisterResult Registry::Register(const Manifest& manifest, Source source) {
    const auto minimum = ParseVersion(manifest.minDeskBrain);
    if (minimum && !VersionAtLeast(hostVersion_, *minimum))
        return RegisterResult::HostTooOld;
    if (!ValidateManifest(manifest, hostVersion_).empty())
        return RegisterResult::Invalid;
    if (Find(manifest.id)) return RegisterResult::Duplicate;
    plugins_.push_back({manifest, source, true});
    return RegisterResult::Ok;
}
bool Registry::Unregister(const std::string& pluginId) {
    const auto it = std::find_if(plugins_.begin(), plugins_.end(),
        [&](const RegisteredPlugin& p) { return p.manifest.id == pluginId; });
    if (it == plugins_.end()) return false;
    plugins_.erase(it);
    instances_.erase(std::remove_if(instances_.begin(), instances_.end(),
        [&](const Instance& i) { return i.pluginId == pluginId; }),
        instances_.end());
    return true;
}
bool Registry::SetEnabled(const std::string& pluginId, bool enabled) {
    for (auto& plugin : plugins_)
        if (plugin.manifest.id == pluginId) { plugin.enabled = enabled; return true; }
    return false;
}
const RegisteredPlugin* Registry::Find(const std::string& pluginId) const {
    for (const auto& plugin : plugins_)
        if (plugin.manifest.id == pluginId) return &plugin;
    return nullptr;
}
std::vector<const RegisteredPlugin*> Registry::List() const {
    std::vector<const RegisteredPlugin*> out;
    for (const auto& plugin : plugins_) out.push_back(&plugin);
    return out;
}
bool Registry::CanUse(const std::string& pluginId, Permission permission) const {
    const auto* plugin = Find(pluginId);
    if (!plugin || !plugin->enabled) return false;
    const auto& declared = plugin->manifest.permissions;
    return std::find(declared.begin(), declared.end(), permission) != declared.end();
}
bool Registry::CanCallBridge(const std::string& pluginId,
                             const std::string& method) const {
    const auto* plugin = Find(pluginId);
    if (!plugin || !plugin->enabled) return false;
    if (method == "theme.get" || method == "settings.get" ||
        method == "system.now") return true;
    if (method == "storage.get" || method == "storage.set")
        return CanUse(pluginId, Permission::Storage);
    if (method == "network.fetch") return CanUse(pluginId, Permission::Network);
    if (method == "system.info") return CanUse(pluginId, Permission::SystemInfo);
    if (method == "media.control" || method == "media.state")
        return CanUse(pluginId, Permission::MediaControl);
    return false; // unknown method: fail closed
}
std::optional<Instance> Registry::CreateInstance(
        const std::string& pluginId, const widgets::Grid& grid,
        const std::vector<widgets::Placement>& occupied) {
    const auto* plugin = Find(pluginId);
    if (!plugin || !plugin->enabled || plugin->manifest.sizes.empty())
        return std::nullopt;
    const auto& size = plugin->manifest.sizes.front();
    const std::string instanceId = pluginId + "#" + std::to_string(nextInstance_);
    auto spot = widgets::FindFreeSpot(grid, occupied, size.w, size.h, instanceId);
    if (!spot) return std::nullopt;
    ++nextInstance_;
    Instance instance{instanceId, pluginId, *spot};
    instances_.push_back(instance);
    return instance;
}
bool Registry::RemoveInstance(const std::string& instanceId) {
    const auto it = std::find_if(instances_.begin(), instances_.end(),
        [&](const Instance& i) { return i.instanceId == instanceId; });
    if (it == instances_.end()) return false;
    instances_.erase(it);
    return true;
}
std::string Registry::StorageKey(const std::string& instanceId,
                                 const std::string& key) {
    std::string clean;
    for (const char c : key)
        clean += (std::isalnum(static_cast<unsigned char>(c)) || c == '-' ||
                  c == '_' || c == '.') ? c : '_';
    return "plugin-storage/" + instanceId + "/" + clean;
}
} // namespace deskbrain::plugins
