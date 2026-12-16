# 贡献指南

## 开发环境

- core：CMake 3.25+、C++20 编译器（Linux g++/clang 或 Windows MSVC）
- UI 原型：任意现代浏览器直接打开 `ui/index.html`
- 资源：Python 3.10+（仅标准库）

## 常用命令

```bash
cmake -S . -B build && cmake --build build
ctest --test-dir build --output-on-failure
node --check ui/js/app.js
python3 tools/generate_resources.py
```

## 规则

- 业务逻辑进 `core/` 并补单元测试；`platform/windows/` 只做系统报告与执行。
- 不引入第三方依赖（core/UI/资源生成均零依赖），确需引入先开 Issue 讨论许可。
- 资源不手改：改 `tools/generate_resources.py` 后重跑，catalog 随之更新。
- 不使用原项目（Lume）的名称、图标与素材；新素材必须自生成或许可清晰并注明来源。
- 提交说明写清改动、验证方式与未验证项；Windows 行为没实机测就明确标注。
