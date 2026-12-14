import { getConfig } from "./config/env.js";

const config = getConfig();

const androidCaps = {
  platformName: config.platformName,
  "appium:automationName": "UiAutomator2",
  "appium:deviceName": config.deviceName,
  "appium:app": config.appPath || undefined,
  "appium:appPackage": config.appPackage || undefined,
  "appium:appActivity": config.appActivity || undefined,
  "appium:noReset": false,
  "appium:newCommandTimeout": 240,
} as const;

const iosCaps = {
  platformName: config.platformName,
  "appium:automationName": "XCUITest",
  "appium:deviceName": config.deviceName,
  "appium:app": config.appPath || undefined,
  "appium:bundleId": config.bundleId || undefined,
  "appium:noReset": false,
  "appium:newCommandTimeout": 240,
} as const;

export const wdioConfig = {
  runner: "local",
  specs: ["./tests/mobile/**/*.spec.ts"],
  maxInstances: 1,
  hostname: config.appiumHost,
  port: config.appiumPort,
  path: "/",
  capabilities: [
    {
      ...(config.platformName === "iOS" ? iosCaps : androidCaps),
      ...(config.platformVersion ? { "appium:platformVersion": config.platformVersion } : {}),
    },
  ],
  services: ["appium"],
  framework: "mocha",
  reporters: ["spec"],
  mochaOpts: {
    timeout: 120_000,
    retries: config.ci ? 1 : 0,
  },
  logLevel: "warn",
  outputDir: "wdio-logs",
} as const;

export default wdioConfig;
