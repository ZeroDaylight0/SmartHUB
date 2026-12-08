package io.github.zerodaylight0.smarthub;

import android.annotation.SuppressLint;
import android.app.Activity;
import android.content.SharedPreferences;
import android.graphics.Color;
import android.net.Uri;
import android.os.Build;
import android.os.Bundle;
import android.view.View;
import android.view.WindowInsets;
import android.webkit.JavascriptInterface;
import android.webkit.WebChromeClient;
import android.webkit.WebResourceError;
import android.webkit.WebResourceRequest;
import android.webkit.WebResourceResponse;
import android.webkit.WebSettings;
import android.webkit.WebView;
import android.webkit.WebViewClient;
import android.widget.FrameLayout;

import androidx.webkit.WebViewAssetLoader;

/**
 * SmartHub for Android: the same interface as on the PC, in one window.
 * The start screen asks for the address of SmartHub in the home network
 * (or opens the demo with sample data that ships inside the app).
 */
public class MainActivity extends Activity {

    private static final String ASSETS = "https://appassets.androidplatform.net/assets/";
    private static final String START = ASSETS + "start.html";
    private static final String DEMO = ASSETS + "demo/index.html";

    private WebView web;
    private SharedPreferences prefs;
    private WebViewAssetLoader assets;

    @SuppressLint({"SetJavaScriptEnabled", "AddJavascriptInterface"})
    @Override
    protected void onCreate(Bundle state) {
        super.onCreate(state);
        prefs = getSharedPreferences("smarthub", MODE_PRIVATE);
        assets = new WebViewAssetLoader.Builder()
                .addPathHandler("/assets/", new WebViewAssetLoader.AssetsPathHandler(this))
                .build();

        web = new WebView(this);
        web.setBackgroundColor(Color.parseColor("#0B0910"));
        FrameLayout root = new FrameLayout(this);
        root.setBackgroundColor(Color.parseColor("#0B0910"));
        root.addView(web, new FrameLayout.LayoutParams(-1, -1));
        setContentView(root);

        // Android 11+: draw under the system bars ourselves and keep the page clear of them
        // and of the keyboard (Android 15 makes this the only mode anyway)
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
        s.setLoadWithOverviewMode(false);
        s.setUseWideViewPort(true);
        s.setSupportZoom(false);
        s.setAllowFileAccess(false);
        s.setMixedContentMode(WebSettings.MIXED_CONTENT_COMPATIBILITY_MODE);

        web.addJavascriptInterface(new Bridge(), "SmartHubApp");
        web.setWebChromeClient(new WebChromeClient());
        web.setWebViewClient(new Client());

        if (state != null) {
            web.restoreState(state);
        } else {
            String server = prefs.getString("server", "");
            if (prefs.getBoolean("auto", false) && !server.isEmpty()) open(server);
            else if (prefs.getBoolean("demo", false)) web.loadUrl(DEMO);
            else showStart(null);
        }
    }

    @Override
    protected void onSaveInstanceState(Bundle out) {
        super.onSaveInstanceState(out);
        web.saveState(out);
    }

    @Override
    public void onBackPressed() {
        if (web.canGoBack()) web.goBack();
        else super.onBackPressed();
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
        super.onDestroy();
    }

    private void open(String server) {
        web.loadUrl(server);
    }

    private void showStart(String error) {
        String url = START;
        if (error != null) url += "?error=" + Uri.encode(error);
        web.loadUrl(url);
        web.clearHistory();
    }

    /** "192.168.1.50", "192.168.1.50:8787" or a full http:// address. */
    static String normalize(String input) {
        String s = input.trim();
        if (s.isEmpty()) return "";
        if (!s.matches("(?i)^https?://.*")) s = "http://" + s;
        Uri u = Uri.parse(s);
        if (u.getHost() == null || u.getHost().isEmpty()) return "";
        int port = u.getPort();
        String host = u.getHost().contains(":") ? "[" + u.getHost() + "]" : u.getHost();
        return u.getScheme().toLowerCase() + "://" + host + ":" + (port > 0 ? port : 8787) + "/";
    }

    private class Client extends WebViewClient {
        @Override
        public WebResourceResponse shouldInterceptRequest(WebView view, WebResourceRequest req) {
            return assets.shouldInterceptRequest(req.getUrl());
        }

        @Override
        public void onReceivedError(WebView view, WebResourceRequest req, WebResourceError err) {
            if (!req.isForMainFrame()) return;
            String url = req.getUrl().toString();
            if (url.startsWith(ASSETS)) return;
            prefs.edit().putBoolean("auto", false).apply();
            showStart("Не удалось открыть " + url + " (" + err.getDescription() + ")");
        }

        @Override
        public void onPageFinished(WebView view, String url) {
            // the server answered: open it straight away next time
            String server = prefs.getString("server", "");
            if (!server.isEmpty() && url.startsWith(server)) prefs.edit().putBoolean("auto", true).apply();
        }
    }

    /** Called from the start screen and from the SmartHub settings page. */
    private class Bridge {
        @JavascriptInterface
        public String lastServer() {
            String s = prefs.getString("server", "");
            return s.replaceFirst("^http://", "").replaceFirst("/$", "");
        }

        @JavascriptInterface
        public boolean connect(String input) {
            String server = normalize(input);
            if (server.isEmpty()) return false;
            prefs.edit().putString("server", server).putBoolean("demo", false).putBoolean("auto", false).apply();
            runOnUiThread(() -> open(server));
            return true;
        }

        @JavascriptInterface
        public void demo() {
            prefs.edit().putBoolean("demo", true).putBoolean("auto", false).apply();
            runOnUiThread(() -> web.loadUrl(DEMO));
        }

        @JavascriptInterface
        public void changeServer() {
            prefs.edit().putBoolean("demo", false).putBoolean("auto", false).apply();
            runOnUiThread(() -> showStart(null));
        }

        @JavascriptInterface
        public String version() {
            return BuildConfig.VERSION_NAME;
        }
    }
}
