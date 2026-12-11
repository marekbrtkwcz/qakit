# Project Configuration

Place project-specific configuration modules here (e.g., `env.ts`, `environments.ts`, or feature flags) using an explicit `TestConfig` interface, pure `loadConfig(env)` loader, and frozen lazy `getConfig()` singleton.

Tool runner configs (`vitest.config.ts`, `tsconfig.json`, `biome.json`) stay in the repository root so IDE extensions and CLI tools discover them automatically.
