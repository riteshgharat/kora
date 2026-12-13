---
name: android-context-menu-actions
description: Guides the agent on how to build, compile, and deploy custom Android text selection actions (PROCESS_TEXT), responsive tablet dashboard layouts, and lightweight LLM integrations. Use this skill whenever the user wants to add an option to the text selection context menu (e.g., correct grammar, translate, polish, or summarize selected text), style it with Vercel-like monochrome themes, create maskable launcher icons, or build and deploy Android Jetpack Compose projects.
---

# Android Context Menu Actions & LLM Integrations

This skill provides step-by-step guidance on how to implement native Android context menu actions (using the `PROCESS_TEXT` intent), design responsive user interfaces, and build/deploy the application using command-line tools.

---

## 1. Android Manifest & Activity Config

To add a custom option (e.g., "Correctly") to the standard text selection context menu (Copy, Cut, Paste...), register an Activity in `AndroidManifest.xml` with the `PROCESS_TEXT` intent filter:

```xml
<uses-permission android:name="android.permission.INTERNET" />

<activity
    android:name=".ProcessTextActivity"
    android:exported="true"
    android:label="Correctly"
    android:theme="@style/Theme.Correctly.Translucent">
    <intent-filter>
        <action android:name="android.intent.action.PROCESS_TEXT" />
        <category android:name="android.intent.category.DEFAULT" />
        <data android:mimeType="text/*" />
    </intent-filter>
</activity>
```

### Translucent Overlay Styling
Configure a dialog-style translucent overlay in `res/values/themes.xml` so the user does not leave the host application completely:

```xml
<style name="Theme.Correctly.Translucent" parent="Theme.Correctly">
    <item name="android:windowBackground">@android:color/transparent</item>
    <item name="android:windowIsTranslucent">true</item>
    <item name="android:windowNoTitle">true</item>
    <item name="android:windowContentOverlay">@null</item>
    <item name="android:backgroundDimEnabled">true</item>
    <item name="android:backgroundDimAmount">0.7</item>
</style>
```

---

## 2. Text Selection Processing Logic

Inside the registered `PROCESS_TEXT` activity, extract the selected text from the launch intent and check if it is read-only or editable:

```kotlin
val selectedText = intent.getCharSequenceExtra(Intent.EXTRA_PROCESS_TEXT)?.toString() ?: ""
val isReadOnly = intent.getBooleanExtra(Intent.EXTRA_PROCESS_TEXT_READONLY, false)
```

### Returning Processed Text
* **If editable (`!isReadOnly`)**: Allow replacing the text inline:
  ```kotlin
  val resultIntent = Intent().apply {
      putExtra(Intent.EXTRA_PROCESS_TEXT, correctedText)
  }
  setResult(RESULT_OK, resultIntent)
  finish()
  ```
* **If read-only (`isReadOnly`)**: Disable the "Replace" action and offer a "Copy to Clipboard" action instead.

---

## 3. Dynamic Themes & Responsive UI (Vercel Style)

Implement a dynamic, responsive layout that shifts between phones and tablets (7" and 10" tabs) and supports Vercel-inspired monochrome light/dark modes.

### Vercel Color Tokens (`Color.kt`)
* **Dark Mode**: Background `#000000`, Surface `#0A0A0C`, Borders `#27272A`.
* **Light Mode**: Background `#FFFFFF`, Surface `#FAFAFA`, Borders `#E4E4E7`.

### Responsive Tablet Layout (`MainActivity.kt`)
Use Compose `LocalConfiguration` to dynamically render a split two-column dashboard on tablets (`>= 600dp` width) to optimize screen space:

```kotlin
val configuration = LocalConfiguration.current
val screenWidth = configuration.screenWidthDp
val isTablet = screenWidth >= 600

if (isTablet) {
    Row(
        modifier = Modifier.fillMaxWidth().weight(1f),
        horizontalArrangement = Arrangement.spacedBy(24.dp)
    ) {
        Column(modifier = Modifier.weight(1.1f).verticalScroll(rememberScrollState())) {
            // Column 1: Settings
        }
        Column(modifier = Modifier.weight(0.9f).verticalScroll(rememberScrollState())) {
            // Column 2: Playground & Instructions
        }
    }
} else {
    Column(modifier = Modifier.verticalScroll(rememberScrollState())) {
        // Stacked Phone Layout
    }
}
```

---

## 4. Lightweight LLM Integration (OpenAI Format)

Rather than pulling multiple SDK libraries, use a unified standard OkHttp client to make POST requests to the OpenAI compatible chat completions endpoint of the selected provider (Gemini, Groq, or OpenRouter):

```kotlin
val url = when (provider) {
    "Gemini" -> "https://generativelanguage.googleapis.com/v1beta/openai/chat/completions"
    "Groq" -> "https://api.groq.com/openai/v1/chat/completions"
    "OpenRouter" -> "https://openrouter.ai/api/v1/chat/completions"
    else -> throw Exception("Invalid provider")
}
```
Take the API Key as a Bearer token: `Authorization: Bearer <API_KEY>`.

---

## 5. Maskable Adaptive Launcher Icons

Android Adaptive Icons must sit comfortably inside the **72dp circular safe zone** to prevent clipping by various device shape masks (circle, squircle, square, teardrop).
Scale the foreground path down by 30% by wrapping it in a `<group>` tag inside `ic_launcher_foreground.xml`:

```xml
<vector xmlns:android="http://schemas.android.com/apk/res/android"
    android:width="108dp"
    android:height="108dp"
    android:viewportWidth="108"
    android:viewportHeight="108">
    <group
        android:pivotX="54"
        android:pivotY="54"
        android:scaleX="0.7"
        android:scaleY="0.7">
        <path
            android:pathData="[PATH_DATA_HERE]"
            android:strokeColor="#FFFFFF"
            android:strokeWidth="7.5"
            android:strokeLineCap="round"
            android:strokeLineJoin="round" />
    </group>
</vector>
```

---

## 6. Build & Deploy CLI Checklist

Follow this command sequence to compile, build, and deploy the application:

### Step 1: Check Environment & Devices
Verify that ADB and connected emulators/devices are active:
```powershell
& "C:\Users\RITESH\AppData\Local\Android\Sdk\platform-tools\adb.exe" devices
```

### Step 2: Clean and Rebuild
When resources are updated, Android builds can encounter cache conflicts. **Always run a clean build** when compile metadata or icon assets change:
```powershell
.\gradlew.bat clean assembleDebug
```
*Outputs are saved to:* `app/build/outputs/apk/debug/app-debug.apk`

### Step 3: Install & Deploy
Deploy the debug build directly to the active device/emulator:
```powershell
.\gradlew.bat installDebug
```

### Step 4: Verify Runtime Logs
Monitor live logcat outputs filtered by package name to catch connection errors or setup failures:
```powershell
& "C:\Users\RITESH\AppData\Local\Android\Sdk\platform-tools\adb.exe" logcat *:E
```
