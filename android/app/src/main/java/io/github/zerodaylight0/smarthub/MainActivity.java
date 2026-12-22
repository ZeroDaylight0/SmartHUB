package io.github.zerodaylight0.smarthub;

import android.annotation.SuppressLint;
import android.app.Activity;
import android.content.ContentValues;
import android.content.Intent;
import android.graphics.Color;
import android.net.ConnectivityManager;
import android.net.LinkProperties;
import android.net.Network;
import android.net.Uri;
import android.os.Build;
import android.os.Bundle;
import android.os.Environment;
import android.provider.MediaStore;
import android.view.WindowInsets;
import android.webkit.JavascriptInterface;
import android.webkit.ValueCallback;
import android.webkit.WebChromeClient;
import android.webkit.WebResourceRequest;
import android.webkit.WebResourceResponse;
import android.webkit.WebSettings;
import android.webkit.WebView;
import android.webkit.WebViewClient;
import android.widget.FrameLayout;

import androidx.webkit.WebViewAssetLoader;

import java.io.File;
import java.io.FileOutputStream;
import java.io.OutputStream;
import java.io.RandomAccessFile;
import java.net.HttpURLConnection;
import java.net.InetAddress;
import java.net.URL;
import java.nio.charset.StandardCharsets;
import java.util.ArrayList;
import java.util.List;

/**
 * SmartHub on the phone: the same Go engine as SmartHub.exe runs inside the app
 * (MQTT, openHAB, Node-RED, discovery, wizard) and the same interface is shown in a WebView.
 * No PC is needed.
 */
public class MainActivity extends Activity {

    private static final String ENGINE = "http://127.0.0.1:8787/";
    private static final String ASSETS = "https://appassets.androidplatform.net/assets/";
    private static final int PICK_FILE = 1;

    private static Process engine; // survives activity re-creation (rotation, theme change)

    private WebView web;
    private WebViewAssetLoader assets;
    private ValueCallback<Uri[]> pending;

    @SuppressLint({"SetJavaScriptEnabled", "AddJavascriptInterface"})
    @Override
    protected void onCreate(Bundle state) {
        super.onCreate(state);
        assets = new WebViewAssetLoader.Builder()
                .addPathHandler("/assets/", new WebViewAssetLoader.AssetsPathHandler(this))
                .build();

        web = new WebView(this);
        web.setBackgroundColor(Color.parseColor("#0B0910"));
        FrameLayout root = new FrameLayout(this);
        root.setBackgroundColor(Color.parseColor("#0B0910"));
        root.addView(web, new FrameLayout.LayoutParams(-1, -1));
        setContentView(root);

        // Android 11+: draw under the system bars and keep the page clear of them and of the keyboard
        if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.R) {
            getWindow().setDecorFitsSystemWindows(false);
            root.setOnApplyWindowInsetsListener((v, insets) -> {
                int types = WindowInsets.Type.systemBars() | WindowInsets.Type.ime() | WindowInsets.Type.displayCutout();
                android.graphics.Insets i = insets.getInsets(types);
                v.setPadding(i.left, i.top, i.right, i.bottom);
                return WindowInsets.CONSUMED;
            });
        }

        WebSettings s = web.getSettings();
        s.setJavaScriptEnabled(true);
        s.setDomStorageEnabled(true);
        s.setMediaPlaybackRequiresUserGesture(false);
        s.setUseWideViewPort(true);
        s.setSupportZoom(false);
        s.setAllowFileAccess(false);
        s.setMixedContentMode(WebSettings.MIXED_CONTENT_COMPATIBILITY_MODE);

        web.addJavascriptInterface(new Bridge(), "SmartHubApp");
        web.setWebChromeClient(new Chrome());
        web.setWebViewClient(new Client());

        if (state != null && engine != null && engine.isAlive()) {
            web.restoreState(state);
        } else {
            web.loadUrl(ASSETS + "start.html");
            new Thread(this::startEngine, "engine").start();
        }
    }

    // ---------- engine ----------

    private void startEngine() {
        if (!answers()) {
            try {
                if (engine != null) engine.destroy();
                File exe = new File(getApplicationInfo().nativeLibraryDir, "libsmarthub.so");
                ProcessBuilder pb = new ProcessBuilder(exe.getAbsolutePath());
                pb.directory(getFilesDir());
                pb.environment().put("SMARTHUB_NOWINDOW", "1");
                pb.environment().put("SMARTHUB_HOME", getFilesDir().getAbsolutePath());
                pb.environment().put("SMARTHUB_DNS", dnsServers());
                pb.redirectErrorStream(true);
                pb.redirectOutput(new File(getFilesDir(), "engine.out"));
                engine = pb.start();
            } catch (Exception e) {
                fail("Не удалось запустить SmartHub: " + e.getMessage());
                return;
            }
            long until = System.currentTimeMillis() + 20000;
            while (!answers()) {
                if (!engine.isAlive() || System.currentTimeMillis() > until) {
                    fail("SmartHub не запустился.\n\n" + tail(new File(getFilesDir(), "engine.out")));
                    return;
                }
                try {
                    Thread.sleep(150);
                } catch (InterruptedException ignored) {
                    return;
                }
            }
        }
        runOnUiThread(() -> {
            web.loadUrl(ENGINE);
            web.clearHistory();
        });
    }

    private static boolean answers() {
        try {
            HttpURLConnection c = (HttpURLConnection) new URL(ENGINE + "api/status").openConnection();
            c.setConnectTimeout(300);
            c.setReadTimeout(1000);
            boolean ok = c.getResponseCode() == 200;
            c.disconnect();
            return ok;
        } catch (Exception e) {
            return false;
        }
    }

    /** The phone's DNS servers: Android has no /etc/resolv.conf for the engine to read. */
    private String dnsServers() {
        List<String> out = new ArrayList<>();
        try {
            ConnectivityManager cm = getSystemService(ConnectivityManager.class);
            Network n = cm.getActiveNetwork();
            LinkProperties lp = n == null ? null : cm.getLinkProperties(n);
            if (lp != null) for (InetAddress a : lp.getDnsServers()) out.add(a.getHostAddress());
        } catch (Exception ignored) {
        }
        out.add("1.1.1.1");
        return String.join(",", out);
    }

    private void fail(String text) {
        runOnUiThread(() -> web.loadUrl(ASSETS + "start.html?error=" + Uri.encode(text)));
    }

    private static String tail(File f) {
        try (RandomAccessFile r = new RandomAccessFile(f, "r")) {
            long from = Math.max(0, r.length() - 1500);
            byte[] b = new byte[(int) (r.length() - from)];
            r.seek(from);
            r.readFully(b);
            return new String(b, StandardCharsets.UTF_8);
        } catch (Exception e) {
            return "";
        }
    }

    // ---------- activity ----------

    @Override
    protected void onSaveInstanceState(Bundle out) {
        super.onSaveInstanceState(out);
        web.saveState(out);
    }

    @Override
    public void onBackPressed() {
        if (web.canGoBack()) web.goBack();
        else moveTaskToBack(true); // keep the engine running, like minimizing the window on the PC
    }

    @Override
    protected void onResume() {
        super.onResume();
        web.onResume();
    }

    @Override
    protected void onPause() {
        web.onPause();
        super.onPause();
    }

    @Override
    protected void onDestroy() {
        web.destroy();
        if (isFinishing() && engine != null) {
            engine.destroy();
            engine = null;
        }
        super.onDestroy();
    }

    @Override
    protected void onActivityResult(int request, int result, Intent data) {
        super.onActivityResult(request, result, data);
        if (request != PICK_FILE || pending == null) return;
        pending.onReceiveValue(WebChromeClient.FileChooserParams.parseResult(result, data));
        pending = null;
    }

    private class Client extends WebViewClient {
        @Override
        public WebResourceResponse shouldInterceptRequest(WebView view, WebResourceRequest req) {
            return assets.shouldInterceptRequest(req.getUrl());
        }
    }

    /** File picker for "Импорт из файла" in the settings. */
    private class Chrome extends WebChromeClient {
        @Override
        public boolean onShowFileChooser(WebView view, ValueCallback<Uri[]> callback, FileChooserParams params) {
            if (pending != null) pending.onReceiveValue(null);
            pending = callback;
            Intent i = new Intent(Intent.ACTION_GET_CONTENT);
            i.addCategory(Intent.CATEGORY_OPENABLE);
            i.setType("*/*");
            try {
                startActivityForResult(Intent.createChooser(i, "Файл настроек SmartHub"), PICK_FILE);
                return true;
            } catch (Exception e) {
                pending = null;
                return false;
            }
        }
    }

    /** Called from the page. */
    private class Bridge {
        @JavascriptInterface
        public void retry() {
            new Thread(MainActivity.this::startEngine, "engine").start();
        }

        @JavascriptInterface
        public String version() {
            return BuildConfig.VERSION_NAME;
        }

        /** Saves a text file to Downloads, returns where it went or "" on failure. */
        @JavascriptInterface
        public String saveFile(String name, String text) {
            byte[] data = text.getBytes(StandardCharsets.UTF_8);
            try {
                if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.Q) {
                    ContentValues v = new ContentValues();
                    v.put(MediaStore.Downloads.DISPLAY_NAME, name);
                    // the type must fit the name: Android adds ".json" to a .csv saved as JSON
                    v.put(MediaStore.Downloads.MIME_TYPE, name.endsWith(".csv") ? "text/csv" : "application/json");
                    Uri uri = getContentResolver().insert(MediaStore.Downloads.EXTERNAL_CONTENT_URI, v);
                    if (uri == null) return "";
                    try (OutputStream o = getContentResolver().openOutputStream(uri)) {
                        o.write(data);
                    }
                    return "Загрузки/" + name;
                }
                File dir = getExternalFilesDir(Environment.DIRECTORY_DOWNLOADS);
                File f = new File(dir, name);
                try (FileOutputStream o = new FileOutputStream(f)) {
                    o.write(data);
                }
                return f.getAbsolutePath();
            } catch (Exception e) {
                return "";
            }
        }
    }
}
