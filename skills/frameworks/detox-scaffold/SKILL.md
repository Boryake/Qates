---
name: detox-scaffold
description: >
  Scaffolds a Detox mobile testing project for React Native (and Expo bare
  workflow) with gray-box testing config, iOS and Android build/test commands,
  page objects using testID selectors, and gesture helpers. Detox runs inside
  the same process as the app for significantly faster tests than Appium.
  Trigger: When setting up mobile testing for a React Native or Expo app.
license: MIT
metadata:
  author: QATES
  version: "0.1.0"
  agent: qa-automator
  phase: frameworks
---

# Detox Scaffold

## When to Use

- Setting up e2e testing for a React Native or Expo (bare workflow) app
- Migrating from Appium to Detox for speed / RN-native integration
- User asks to "set up Detox" or mentions React Native + e2e testing in the same request
- An Appium suite exists but test runs are painfully slow — Detox is 2-5x faster for RN apps

## When NOT to Use

- Native iOS or Android apps without React Native — use Appium or platform-native frameworks (XCUITest / Espresso)
- Expo managed workflow without `expo prebuild` — Detox requires access to the native iOS/Android projects
- Flutter, Xamarin, or hybrid apps — Detox is React Native-only

## Critical Rules

1. **testID / accessibilityLabel on every tappable element** — non-negotiable. If the RN components don't have them, the test is fragile. Coordinate with dev team or propose a PR.
2. **Gray-box, not black-box** — Detox knows when the RN bridge is idle; use `await` on actions, never arbitrary `sleep()`.
3. **Platform detection at runtime** — `device.getPlatform()` returns `'ios'` or `'android'`; branch conditionals ONLY when behavior genuinely diverges.
4. **Launch the app ONCE per test file** — use `device.launchApp({newInstance: false})` between tests unless you need a cold start.
5. **Snapshot DOM state via `.toBeVisible()`** — Detox's matchers wait automatically; avoid `expect().toExist()` when you mean visible.
6. **Build separately from tests** — `detox build` produces the binary; `detox test` runs against it. CI should cache the build.
7. **Reset app state between tests** — use `device.reloadReactNative()` or a dedicated "reset" deep link; never rely on test order.

## Scaffold Structure

```
e2e/
├── .detoxrc.js                      # Config: builds, devices, runners
├── jest.config.js                    # Jest runner config (Detox uses jest-circus)
├── starter.e2e.js                    # Smoke test — verifies scaffold works
├── pages/
│   ├── base.page.js                  # Shared helpers: tap, type, wait
│   ├── login.page.js                 # One file per screen
│   └── [feature].page.js
├── tests/
│   ├── auth/
│   │   └── login.e2e.js              # One spec per user flow
│   └── [feature]/
│       └── [feature].e2e.js
├── helpers/
│   ├── gestures.js                   # swipe, scroll, long press wrappers
│   ├── permissions.js                # permission mocking per platform
│   └── setup.js                      # beforeAll / afterAll hooks
└── mocks/
    └── server.js                     # Optional: in-process API mock
```

## .detoxrc.js (baseline)

```javascript
/** @type {Detox.DetoxConfig} */
module.exports = {
  testRunner: {
    args: {
      $0: 'jest',
      config: 'e2e/jest.config.js',
    },
    jest: { setupTimeout: 120000 },
  },
  apps: {
    'ios.debug': {
      type: 'ios.app',
      binaryPath: 'ios/build/Build/Products/Debug-iphonesimulator/YourApp.app',
      build:
        'xcodebuild -workspace ios/YourApp.xcworkspace -scheme YourApp -configuration Debug -sdk iphonesimulator -derivedDataPath ios/build',
    },
    'android.debug': {
      type: 'android.apk',
      binaryPath: 'android/app/build/outputs/apk/debug/app-debug.apk',
      build:
        'cd android && ./gradlew assembleDebug assembleAndroidTest -DtestBuildType=debug',
      reversePorts: [8081],
    },
  },
  devices: {
    simulator: {
      type: 'ios.simulator',
      device: { type: 'iPhone 15' },
    },
    emulator: {
      type: 'android.emulator',
      device: { avdName: 'Pixel_7_API_34' },
    },
  },
  configurations: {
    'ios.sim.debug': {
      device: 'simulator',
      app: 'ios.debug',
    },
    'android.emu.debug': {
      device: 'emulator',
      app: 'android.debug',
    },
  },
};
```

## Page Object Pattern

```javascript
// e2e/pages/base.page.js
class BasePage {
  async tap(testID) {
    await element(by.id(testID)).tap();
  }

  async typeText(testID, text) {
    await element(by.id(testID)).typeText(text);
    // Dismiss keyboard on iOS — it covers next fields and hides success state
    if (device.getPlatform() === 'ios') {
      await element(by.id(testID)).tapReturnKey();
    }
  }

  async waitForVisible(testID, timeout = 10000) {
    await waitFor(element(by.id(testID)))
      .toBeVisible()
      .withTimeout(timeout);
  }

  async isVisible(testID) {
    try {
      await expect(element(by.id(testID))).toBeVisible();
      return true;
    } catch {
      return false;
    }
  }
}

module.exports = BasePage;
```

```javascript
// e2e/pages/login.page.js
const BasePage = require('./base.page');

class LoginPage extends BasePage {
  async login(email, password) {
    await this.typeText('login-email-input', email);
    await this.typeText('login-password-input', password);
    await this.tap('login-submit-button');
  }

  async expectLoggedIn() {
    await this.waitForVisible('home-screen-header');
  }

  async expectErrorShown(text) {
    await waitFor(element(by.text(text))).toBeVisible().withTimeout(5000);
  }
}

module.exports = new LoginPage();
```

## Gesture Helpers

```javascript
// e2e/helpers/gestures.js
async function swipeUp(testID) {
  await element(by.id(testID)).swipe('up', 'fast', 0.7);
}

async function scrollToFind(scrollViewTestID, targetTestID, direction = 'down') {
  await waitFor(element(by.id(targetTestID)))
    .toBeVisible()
    .whileElement(by.id(scrollViewTestID))
    .scroll(200, direction);
}

async function pullToRefresh(scrollViewTestID) {
  await element(by.id(scrollViewTestID)).swipe('down', 'slow', 0.9);
}

module.exports = { swipeUp, scrollToFind, pullToRefresh };
```

## Starter Spec (MUST run green after scaffold)

```javascript
// e2e/starter.e2e.js
describe('Scaffold health check', () => {
  beforeAll(async () => {
    await device.launchApp();
  });

  beforeEach(async () => {
    await device.reloadReactNative();
  });

  it('launches the app and shows initial screen', async () => {
    // Replace 'app-root' with a testID that always exists in your app's entry screen
    await waitFor(element(by.id('app-root'))).toBeVisible().withTimeout(10000);
  });
});
```

## Build + Run Commands

```bash
# iOS: build once, then run tests against the simulator
detox build --configuration ios.sim.debug
detox test --configuration ios.sim.debug

# Android: build APK + test APK, then run on emulator
detox build --configuration android.emu.debug
detox test --configuration android.emu.debug

# Run a single spec file
detox test --configuration ios.sim.debug e2e/tests/auth/login.e2e.js

# Debug a flaky test
detox test --configuration ios.sim.debug --loglevel trace --artifacts-location e2e/artifacts
```

## Expo Caveat (critical)

Detox does NOT work with the Expo managed workflow. If the app uses `expo start`, you need to either:

1. Switch to **Expo bare workflow** via `expo prebuild` (creates `ios/` and `android/` native projects)
2. Use **Maestro** or **Appium** as alternative (Maestro has first-class Expo support)

If the user is on managed Expo and does NOT want to eject, recommend Maestro and do NOT scaffold Detox — it will not work.

## Validation (MANDATORY)

After scaffolding, you MUST:

1. Run `detox build --configuration ios.sim.debug` (or android) — must produce a binary without errors
2. Run `detox test --configuration ios.sim.debug e2e/starter.e2e.js` — the starter spec must pass
3. If the starter fails because the app has no `app-root` testID, replace it with an existing testID OR ask the dev to add one; do NOT hand over a red scaffold and call it done
4. Report: platforms built, starter test result, list of files created

Never hand off a scaffold you haven't verified launches.

## Output

After scaffolding, return:

```markdown
## Detox Scaffold — [Project Name]

### Built
| Platform | Configuration | Binary Path |
|----------|---------------|-------------|
| iOS | ios.sim.debug | ios/build/Build/Products/Debug-iphonesimulator/YourApp.app |
| Android | android.emu.debug | android/app/build/outputs/apk/debug/app-debug.apk |

### Starter Spec Result
- ios.sim.debug: PASS (Xs)
- android.emu.debug: PASS (Xs)

### Files Created
- e2e/.detoxrc.js
- e2e/jest.config.js
- e2e/starter.e2e.js
- e2e/pages/base.page.js
- e2e/helpers/gestures.js

### Next Steps
- Add testID to the entry screen's root View (if missing)
- Create page objects for the first real user flow
- Wire Detox into CI (build + test caching recommended)
```
