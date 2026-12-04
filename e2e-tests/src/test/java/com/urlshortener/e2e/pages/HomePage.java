package com.urlshortener.e2e.pages;

import com.microsoft.playwright.Locator;
import com.microsoft.playwright.Page;
import com.microsoft.playwright.options.AriaRole;

import static com.microsoft.playwright.assertions.PlaywrightAssertions.assertThat;

public class HomePage {

    private final Page page;
    private final Locator longUrlInput;
    private final Locator customCodeInput;
    private final Locator shortenButton;
    private final Locator successHeading;

    public HomePage(Page page) {
        this.page = page;
        this.longUrlInput = page.getByLabel("Enter a long URL:");
        this.customCodeInput = page.getByLabel("Custom short code (optional):");
        this.shortenButton = page.getByRole(AriaRole.BUTTON, new Page.GetByRoleOptions().setName("Shorten URL"));
        this.successHeading = page.getByRole(AriaRole.HEADING,
                new Page.GetByRoleOptions().setName("URL Shortened Successfully!"));
    }

    public HomePage open() {
        page.navigate("/");
        assertThat(longUrlInput).isVisible();
        return this;
    }

    public void shorten(String longUrl, String customCode) {
        longUrlInput.fill(longUrl);
        customCodeInput.fill(customCode);
        shortenButton.click();
        assertThat(successHeading).isVisible();
    }
}
