import dotenv from "dotenv";
import { z } from "zod";

export interface TestConfig {
  readonly baseUrl: string;
  readonly appiumHost: string;
  readonly appiumPort: number;
  readonly platformName: "Android" | "iOS";
  readonly platformVersion: string;
  readonly deviceName: string;
  readonly appPath: string;
  readonly appPackage: string;
  readonly appActivity: string;
  readonly bundleId: string;
  readonly ci: boolean;
}

const ConfigSchema = z.object({
  BASE_URL: z.string().trim().min(1).default("http://localhost:3000"),
  APPIUM_HOST: z.string().trim().min(1).default("127.0.0.1"),
  APPIUM_PORT: z.coerce.number().int().positive().default(4723),
  PLATFORM_NAME: z.enum(["Android", "iOS"]).default("Android"),
  PLATFORM_VERSION: z.string().trim().default(""),
  DEVICE_NAME: z.string().trim().min(1).default("emulator-5554"),
  APP_PATH: z.string().trim().default(""),
  APP_PACKAGE: z.string().trim().default(""),
  APP_ACTIVITY: z.string().trim().default(""),
  BUNDLE_ID: z.string().trim().default(""),
  CI: z.string().optional(),
});

export function loadConfig(env: Record<string, string | undefined> = process.env): TestConfig {
  const parsed = ConfigSchema.parse({
    BASE_URL: env.BASE_URL?.trim() || undefined,
    APPIUM_HOST: env.APPIUM_HOST?.trim() || undefined,
    APPIUM_PORT: env.APPIUM_PORT?.trim() || undefined,
    PLATFORM_NAME: env.PLATFORM_NAME?.trim() || undefined,
    PLATFORM_VERSION: env.PLATFORM_VERSION?.trim() || undefined,
    DEVICE_NAME: env.DEVICE_NAME?.trim() || undefined,
    APP_PATH: env.APP_PATH?.trim() || undefined,
    APP_PACKAGE: env.APP_PACKAGE?.trim() || undefined,
    APP_ACTIVITY: env.APP_ACTIVITY?.trim() || undefined,
    BUNDLE_ID: env.BUNDLE_ID?.trim() || undefined,
    CI: env.CI,
  });

  return Object.freeze({
    baseUrl: parsed.BASE_URL,
    appiumHost: parsed.APPIUM_HOST,
    appiumPort: parsed.APPIUM_PORT,
    platformName: parsed.PLATFORM_NAME,
    platformVersion: parsed.PLATFORM_VERSION,
    deviceName: parsed.DEVICE_NAME,
    appPath: parsed.APP_PATH,
    appPackage: parsed.APP_PACKAGE,
    appActivity: parsed.APP_ACTIVITY,
    bundleId: parsed.BUNDLE_ID,
    ci: Boolean(parsed.CI),
  });
}

let instance: TestConfig | undefined;

export function getConfig(): TestConfig {
  if (!instance) {
    dotenv.config({ quiet: true });
    instance = loadConfig();
  }
  return instance;
}

export function resetConfigForTests(): void {
  instance = undefined;
}
