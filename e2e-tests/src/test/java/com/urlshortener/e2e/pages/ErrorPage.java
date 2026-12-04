package com.urlshortener.e2e.pages;

import com.microsoft.playwright.Locator;
import com.microsoft.playwright.Page;
import com.microsoft.playwright.options.AriaRole;

public class ErrorPage {

    private final Locator heading;
    private final Locator message;
    private final Locator goHomeLink;

    public ErrorPage(Page page) {
        this.heading = page.getByRole(AriaRole.HEADING, new Page.GetByRoleOptions().setName("Error"));
        this.message = page.getByText("URL not found");
        this.goHomeLink = page.getByRole(AriaRole.LINK, new Page.GetByRoleOptions().setName("Go Home"));
    }

    public Locator heading() {
        return heading;
    }

    public Locator message() {
        return message;
    }

    public Locator goHomeLink() {
        return goHomeLink;
    }
}
