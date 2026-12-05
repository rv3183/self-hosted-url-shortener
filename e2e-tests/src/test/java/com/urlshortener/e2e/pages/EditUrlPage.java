package com.urlshortener.e2e.pages;

import com.microsoft.playwright.Locator;
import com.microsoft.playwright.Page;
import com.microsoft.playwright.Response;
import com.microsoft.playwright.options.AriaRole;

import static com.microsoft.playwright.assertions.PlaywrightAssertions.assertThat;

public class EditUrlPage {

    private final Page page;
    private final Locator heading;
    private final Locator shortCodeInput;
    private final Locator destinationInput;
    private final Locator saveButton;
    private final Locator cancelLink;
    private final Locator errorAlert;

    public EditUrlPage(Page page) {
        this.page = page;
        this.heading = page.getByRole(AriaRole.HEADING, new Page.GetByRoleOptions().setName("Edit Destination"));
        this.shortCodeInput = page.getByLabel("Short code");
        this.destinationInput = page.getByLabel("Destination URL");
        this.saveButton = page.getByRole(AriaRole.BUTTON, new Page.GetByRoleOptions().setName("Save"));
        this.cancelLink = page.getByRole(AriaRole.LINK, new Page.GetByRoleOptions().setName("Cancel"));
        this.errorAlert = page.getByRole(AriaRole.ALERT);
    }

    public EditUrlPage open(String code) {
        page.navigate("/urls/" + code + "/edit");
        waitUntilLoaded();
        return this;
    }

    public Response openRaw(String code) {
        return page.navigate("/urls/" + code + "/edit");
    }

    public void waitUntilLoaded() {
        assertThat(heading).isVisible();
    }

    public Locator heading() {
        return heading;
    }

    public Locator shortCodeInput() {
        return shortCodeInput;
    }

    public Locator destinationInput() {
        return destinationInput;
    }

    public Locator errorAlert() {
        return errorAlert;
    }

    public EditUrlPage enterDestination(String value) {
        destinationInput.fill(value);
        return this;
    }

    public void clickSave() {
        saveButton.click();
    }

    public void saveDestination(String value) {
        enterDestination(value).clickSave();
    }

    public void clickCancel() {
        cancelLink.click();
    }

    public boolean isDestinationMissingValue() {
        return (Boolean) destinationInput.evaluate("el => el.validity.valueMissing");
    }
}
