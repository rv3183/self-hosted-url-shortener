package com.urlshortener.e2e;

import com.microsoft.playwright.Browser;
import com.microsoft.playwright.BrowserContext;
import com.microsoft.playwright.BrowserType;
import com.microsoft.playwright.Page;
import com.microsoft.playwright.Playwright;
import com.urlshortener.e2e.pages.HomePage;
import com.urlshortener.e2e.pages.UrlListPage;
import org.junit.jupiter.api.AfterAll;
import org.junit.jupiter.api.AfterEach;
import org.junit.jupiter.api.BeforeAll;
import org.junit.jupiter.api.BeforeEach;

import java.util.ArrayList;
import java.util.List;
import java.util.UUID;

public abstract class BaseE2ETest {

    protected static final String BASE_URL =
            System.getProperty("baseUrl", "http://localhost:57340").replaceAll("/+$", "");

    private static Playwright playwright;
    private static Browser browser;

    protected BrowserContext context;
    protected Page page;

    private final List<String> createdCodes = new ArrayList<>();

    @BeforeAll
    static void launchBrowser() {
        playwright = Playwright.create();
        browser = playwright.chromium().launch(new BrowserType.LaunchOptions().setHeadless(false));
    }

    @AfterAll
    static void closeBrowser() {
        if (browser != null) {
            browser.close();
        }
        if (playwright != null) {
            playwright.close();
        }
    }

    @BeforeEach
    void createContext() {
        context = browser.newContext(new Browser.NewContextOptions().setBaseURL(BASE_URL));
        page = context.newPage();
        page.setDefaultTimeout(10_000);
        page.onDialog(dialog -> dialog.accept());
    }

    @AfterEach
    void cleanUpCreatedUrls() {
        try {
            UrlListPage list = new UrlListPage(page);
            for (String code : createdCodes) {
                list.open();
                if (list.hasRow(code)) {
                    list.delete(code);
                }
            }
        } finally {
            createdCodes.clear();
            context.close();
        }
    }

    protected static String uniqueCode() {
        return "e2e-" + UUID.randomUUID().toString().replace("-", "").substring(0, 8);
    }

    protected String createShortUrl(String longUrl) {
        String code = uniqueCode();
        createdCodes.add(code);
        new HomePage(page).open().shorten(longUrl, code);
        return code;
    }
}
