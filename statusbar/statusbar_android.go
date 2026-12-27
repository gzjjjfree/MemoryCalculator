// statusbar/statusbar_android.go
//go:build android

package statusbar

/*
#cgo LDFLAGS: -landroid -llog
#include <jni.h>
#include <android/log.h>

// jniClearException 检查并清除挂起的 JNI 异常，存在异常时返回 1。
// JNI 调用失败（如 FindClass/GetMethodID 抛出 NoSuchMethodError/NoClassDefFoundError）
// 会遗留 pending exception，此时继续调用其他 JNI 函数属未定义行为，必须及时清除。
static int jniClearException(JNIEnv *env, const char *where) {
    if ((*env)->ExceptionCheck(env)) {
        __android_log_print(ANDROID_LOG_ERROR, "StatusBar", "JNI exception at %s", where);
        (*env)->ExceptionClear(env);
        return 1;
    }
    return 0;
}

void setLightStatusBar(uintptr_t envPtr, uintptr_t activityPtr) {
    JNIEnv *env = (JNIEnv *)envPtr;
    jobject activity = (jobject)activityPtr;

    if (!env || !activity) {
        __android_log_print(ANDROID_LOG_ERROR, "StatusBar", "JNIEnv or Activity is NULL");
        return;
    }

    // Get Build.VERSION.SDK_INT
    jclass versionClass = (*env)->FindClass(env, "android/os/Build$VERSION");
    if (!versionClass || jniClearException(env, "FindClass Build$VERSION")) {
        __android_log_print(ANDROID_LOG_ERROR, "StatusBar", "Failed to find Build.VERSION");
        return;
    }
    jfieldID sdkIntField = (*env)->GetStaticFieldID(env, versionClass, "SDK_INT", "I");
    if (!sdkIntField || jniClearException(env, "GetStaticFieldID SDK_INT")) {
        __android_log_print(ANDROID_LOG_ERROR, "StatusBar", "Failed to find SDK_INT field");
        return;
    }
    jint sdkInt = (*env)->GetStaticIntField(env, versionClass, sdkIntField);
    if (jniClearException(env, "GetStaticIntField SDK_INT")) {
        return;
    }
    __android_log_print(ANDROID_LOG_INFO, "StatusBar", "Android SDK_INT: %d", sdkInt);

    // Get Window: activity.getWindow()
    jclass activityClass = (*env)->GetObjectClass(env, activity);
    if (!activityClass || jniClearException(env, "GetObjectClass activity")) {
        return;
    }
    jmethodID getWindowMethod = (*env)->GetMethodID(env, activityClass, "getWindow", "()Landroid/view/Window;");
    if (!getWindowMethod || jniClearException(env, "GetMethodID getWindow")) {
        __android_log_print(ANDROID_LOG_ERROR, "StatusBar", "Failed to find getWindow method");
        return;
    }
    jobject window = (*env)->CallObjectMethod(env, activity, getWindowMethod);
    if (!window || jniClearException(env, "CallObjectMethod getWindow")) {
        __android_log_print(ANDROID_LOG_ERROR, "StatusBar", "Window object is NULL");
        return;
    }

    if (sdkInt >= 30) {
        // SDK >= 30 (Android 11+): WindowInsetsController controller = window.getInsetsController();
        // controller.setSystemBarsAppearance(APPEARANCE_LIGHT_STATUS_BARS, APPEARANCE_LIGHT_STATUS_BARS);
        jclass windowClass = (*env)->GetObjectClass(env, window);
        if (!windowClass || jniClearException(env, "GetObjectClass window")) {
            return;
        }
        jmethodID getInsetsControllerMethod = (*env)->GetMethodID(env, windowClass, "getInsetsController", "()Landroid/view/WindowInsetsController;");
        if (getInsetsControllerMethod && !jniClearException(env, "GetMethodID getInsetsController")) {
            jobject insetsController = (*env)->CallObjectMethod(env, window, getInsetsControllerMethod);
            if (insetsController && !jniClearException(env, "CallObjectMethod getInsetsController")) {
                jclass controllerClass = (*env)->GetObjectClass(env, insetsController);
                // APPEARANCE_LIGHT_STATUS_BARS = 8
                if (controllerClass && !jniClearException(env, "GetObjectClass insetsController")) {
                    jmethodID setSystemBarsAppearanceMethod = (*env)->GetMethodID(env, controllerClass, "setSystemBarsAppearance", "(II)V");
                    if (setSystemBarsAppearanceMethod && !jniClearException(env, "GetMethodID setSystemBarsAppearance")) {
                        (*env)->CallVoidMethod(env, insetsController, setSystemBarsAppearanceMethod, 8, 8);
                        jniClearException(env, "CallVoidMethod setSystemBarsAppearance");
                        __android_log_print(ANDROID_LOG_INFO, "StatusBar", "Applied light status bar via WindowInsetsController (API 30+)");
                    }
                }
            }
        }
    } else if (sdkInt >= 23) {
        // 23 <= SDK < 30 (Android 6.0 - 10): View decorView = window.getDecorView();
        // int vis = decorView.getSystemUiVisibility();
        // decorView.setSystemUiVisibility(vis | SYSTEM_UI_FLAG_LIGHT_STATUS_BAR);
        // SYSTEM_UI_FLAG_LIGHT_STATUS_BAR = 0x00002000 (8192)
        jclass windowClass = (*env)->GetObjectClass(env, window);
        if (!windowClass || jniClearException(env, "GetObjectClass window")) {
            return;
        }
        jmethodID getDecorViewMethod = (*env)->GetMethodID(env, windowClass, "getDecorView", "()Landroid/view/View;");
        if (getDecorViewMethod && !jniClearException(env, "GetMethodID getDecorView")) {
            jobject decorView = (*env)->CallObjectMethod(env, window, getDecorViewMethod);
            if (decorView && !jniClearException(env, "CallObjectMethod getDecorView")) {
                jclass viewClass = (*env)->GetObjectClass(env, decorView);
                if (viewClass && !jniClearException(env, "GetObjectClass decorView")) {
                    jmethodID getVisMethod = (*env)->GetMethodID(env, viewClass, "getSystemUiVisibility", "()I");
                    jmethodID setVisMethod = (*env)->GetMethodID(env, viewClass, "setSystemUiVisibility", "(I)V");
                    if (getVisMethod && setVisMethod && !jniClearException(env, "GetMethodID systemUiVisibility")) {
                        jint vis = (*env)->CallIntMethod(env, decorView, getVisMethod);
                        if (!jniClearException(env, "CallIntMethod getSystemUiVisibility")) {
                            jint lightStatusBarFlag = 0x00002000; // SYSTEM_UI_FLAG_LIGHT_STATUS_BAR
                            (*env)->CallVoidMethod(env, decorView, setVisMethod, vis | lightStatusBarFlag);
                            jniClearException(env, "CallVoidMethod setSystemUiVisibility");
                            __android_log_print(ANDROID_LOG_INFO, "StatusBar", "Applied light status bar via setSystemUiVisibility (API 23-29)");
                        }
                    }
                }
            }
        }
    }
}
*/
import "C"

import (
	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/driver"
)

// AdaptStatusBar applies light status bar styling (dark icons) on Android devices.
func AdaptStatusBar(a fyne.App) {
	apply := func() {
		_ = driver.RunNative(func(ctx any) error {
			if ac, ok := ctx.(*driver.AndroidContext); ok {
				C.setLightStatusBar(C.uintptr_t(ac.Env), C.uintptr_t(ac.Ctx))
			}
			return nil
		})
	}

	apply()
	a.Lifecycle().SetOnStarted(func() {
		apply()
	})
	a.Lifecycle().SetOnEnteredForeground(func() {
		apply()
	})
}
