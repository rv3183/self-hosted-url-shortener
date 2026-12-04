package com.urlshortener.e2e.pages;

import com.microsoft.playwright.Locator;
import com.microsoft.playwright.Page;
import com.microsoft.playwright.options.AriaRole;

import static com.microsoft.playwright.assertions.PlaywrightAssertions.assertThat;

public class UrlListPage {

    private final Page page;
    private final Locator heading;
    private final Locator notice;

    public UrlListPage(Page page) {
        this.page = page;
        this.heading = page.getByRole(AriaRole.HEADING, new Page.GetByRoleOptions().setName("My Shortened URLs"));
        this.notice = page.getByRole(AriaRole.STATUS);
    }

    public UrlListPage open() {
        page.navigate("/urls");
        assertThat(heading).isVisible();
        return this;
    }

    public UrlListPage openWithUpdatedParam(String rawValue) {
        page.navigate("/urls?updated=" + rawValue);
        assertThat(heading).isVisible();
        return this;
    }

    public Locator row(String code) {
        return page.getByRole(AriaRole.ROW).filter(new Locator.FilterOptions().setHasText("/" + code));
    }

    public boolean hasRow(String code) {
        return row(code).count() > 0;
    }

    public Locator originalUrlCell(String code) {
        return row(code).getByRole(AriaRole.CELL).nth(1);
    }

    public Locator createdCell(String code) {
        return row(code).getByRole(AriaRole.CELL).nth(2);
    }

    public Locator editLink(String code) {
        return row(code).getByRole(AriaRole.LINK, new Locator.GetByRoleOptions().setName("Edit").setExact(true));
    }

    public Locator notice() {
        return notice;
    }

    public EditUrlPage clickEdit(String code) {
        editLink(code).click();
        EditUrlPage editPage = new EditUrlPage(page);
        editPage.waitUntilLoaded();
        return editPage;
    }

    public void delete(String code) {
        row(code).getByRole(AriaRole.LINK, new Locator.GetByRoleOptions().setName("Delete").setExact(true)).click();
        assertThat(row(code)).hasCount(0);
    }
}
