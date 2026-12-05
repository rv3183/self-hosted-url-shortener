package com.urlshortener.e2e.tests;

import com.microsoft.playwright.Response;
import com.microsoft.playwright.Route;
import com.urlshortener.e2e.BaseE2ETest;
import com.urlshortener.e2e.pages.EditUrlPage;
import com.urlshortener.e2e.pages.ErrorPage;
import com.urlshortener.e2e.pages.UrlListPage;
import org.junit.jupiter.api.DisplayName;
import org.junit.jupiter.api.Test;
import org.junit.jupiter.params.ParameterizedTest;
import org.junit.jupiter.params.provider.CsvSource;
import org.junit.jupiter.params.provider.ValueSource;

import java.util.regex.Pattern;

import static com.microsoft.playwright.assertions.PlaywrightAssertions.assertThat;
import static org.junit.jupiter.api.Assertions.assertEquals;
import static org.junit.jupiter.api.Assertions.assertFalse;
import static org.junit.jupiter.api.Assertions.assertTrue;

@DisplayName("URLSRT-33: edit destination of an existing short URL")
class EditDestinationTest extends BaseE2ETest {

    private static final String ORIGINAL = "https://example.com/original";

    @Test
    @DisplayName("Edit link on the list opens a form prepopulated with the current destination")
    void editLinkOpensPrepopulatedForm() {
        String code = createShortUrl(ORIGINAL);

        EditUrlPage edit = new UrlListPage(page).open().clickEdit(code);

        assertThat(page).hasURL(BASE_URL + "/urls/" + code + "/edit");
        assertThat(edit.shortCodeInput()).hasValue(code);
        assertThat(edit.destinationInput()).hasValue(ORIGINAL);
    }

    @Test
    @DisplayName("Short code field is read-only")
    void shortCodeFieldIsReadOnly() {
        String code = createShortUrl(ORIGINAL);

        EditUrlPage edit = new EditUrlPage(page).open(code);

        assertThat(edit.shortCodeInput()).hasAttribute("readonly", "");
        assertThat(edit.shortCodeInput()).not().isEditable();
        assertThat(edit.destinationInput()).isEditable();
    }

    @Test
    @DisplayName("Saving a new destination redirects to the list with a success notice and the new value")
    void savingNewDestinationUpdatesList() {
        String code = createShortUrl(ORIGINAL);
        UrlListPage list = new UrlListPage(page).open();
        String createdBefore = list.createdCell(code).innerText();

        list.clickEdit(code).saveDestination("https://example.com/updated");

        assertThat(page).hasURL(BASE_URL + "/urls?updated=" + code);
        assertThat(list.notice()).hasText("Updated destination for " + code + ".");
        assertThat(list.originalUrlCell(code)).hasText("https://example.com/updated");
        assertThat(list.createdCell(code)).hasText(createdBefore);
    }

    @Test
    @DisplayName("The updated destination persists after reloading the list")
    void updatedDestinationPersistsAfterReload() {
        String code = createShortUrl(ORIGINAL);
        new UrlListPage(page).open().clickEdit(code).saveDestination("https://example.com/persisted");

        UrlListPage list = new UrlListPage(page).open();

        assertThat(list.originalUrlCell(code)).hasText("https://example.com/persisted");
        assertThat(list.notice()).hasCount(0);
    }

    @ParameterizedTest(name = "[{index}] \"{0}\" is stored as \"{1}\"")
    @CsvSource(delimiter = '|', value = {
            "example.org/no-scheme            | https://example.org/no-scheme",
            "http://example.org/plain-http    | http://example.org/plain-http",
            "'  https://example.org/padded  ' | https://example.org/padded"
    })
    @DisplayName("Destination is normalized: https:// added, http:// kept, whitespace trimmed")
    void destinationIsNormalized(String input, String expected) {
        String code = createShortUrl(ORIGINAL);
        UrlListPage list = new UrlListPage(page).open();

        list.clickEdit(code).saveDestination(input);

        assertThat(list.originalUrlCell(code)).hasText(expected);
    }

    @Test
    @DisplayName("The public short link redirects to the updated destination")
    void publicRedirectFollowsUpdatedDestination() {
        String code = createShortUrl(ORIGINAL);
        String newDestination = "https://example.org/redirect-" + code;
        context.route(Pattern.compile("https://example\\.(org|com)/.*"), route ->
                route.fulfill(new Route.FulfillOptions()
                        .setStatus(200).setContentType("text/html").setBody("<html><body>stub</body></html>")));
        new UrlListPage(page).open().clickEdit(code).saveDestination(newDestination);

        page.navigate("/" + code);

        assertThat(page).hasURL(newDestination);
    }

    @Test
    @DisplayName("Editing one URL leaves other URLs unchanged")
    void editingOneUrlDoesNotChangeOthers() {
        String first = createShortUrl("https://example.com/first");
        String second = createShortUrl("https://example.com/second");
        UrlListPage list = new UrlListPage(page).open();

        list.clickEdit(first).saveDestination("https://example.com/first-edited");

        assertThat(list.originalUrlCell(first)).hasText("https://example.com/first-edited");
        assertThat(list.originalUrlCell(second)).hasText("https://example.com/second");
    }

    @Test
    @DisplayName("A URL can be edited repeatedly")
    void urlCanBeEditedRepeatedly() {
        String code = createShortUrl(ORIGINAL);
        UrlListPage list = new UrlListPage(page).open();

        list.clickEdit(code).saveDestination("https://example.com/second");
        assertThat(list.originalUrlCell(code)).hasText("https://example.com/second");

        EditUrlPage edit = list.clickEdit(code);
        assertThat(edit.destinationInput()).hasValue("https://example.com/second");
        edit.saveDestination("https://example.com/third");

        assertThat(list.originalUrlCell(code)).hasText("https://example.com/third");
    }

    @Test
    @DisplayName("Saving the unchanged destination succeeds")
    void savingSameDestinationSucceeds() {
        String code = createShortUrl(ORIGINAL);
        UrlListPage list = new UrlListPage(page).open();

        list.clickEdit(code).clickSave();

        assertThat(list.notice()).hasText("Updated destination for " + code + ".");
        assertThat(list.originalUrlCell(code)).hasText(ORIGINAL);
    }

    @ParameterizedTest(name = "[{index}] invalid destination \"{0}\" is rejected")
    @ValueSource(strings = {"javascript:alert(1)", "not a url !!!", "   "})
    @DisplayName("Invalid destination re-renders the form with an error and keeps the old destination")
    void invalidDestinationIsRejected(String invalid) {
        String code = createShortUrl(ORIGINAL);
        UrlListPage list = new UrlListPage(page).open();
        EditUrlPage edit = list.clickEdit(code);

        edit.saveDestination(invalid);

        assertThat(edit.errorAlert()).hasText("Please enter a valid URL");
        assertThat(page).hasURL(BASE_URL + "/urls/" + code + "/edit");
        assertThat(edit.destinationInput()).hasValue(invalid);
        assertThat(edit.shortCodeInput()).hasValue(code);

        list.open();
        assertThat(list.originalUrlCell(code)).hasText(ORIGINAL);
    }

    @Test
    @DisplayName("After a rejected value the user can correct it and save")
    void canCorrectInvalidValueAndSave() {
        String code = createShortUrl(ORIGINAL);
        UrlListPage list = new UrlListPage(page).open();
        EditUrlPage edit = list.clickEdit(code);
        edit.saveDestination("javascript:alert(1)");
        assertThat(edit.errorAlert()).isVisible();

        edit.saveDestination("https://example.com/corrected");

        assertThat(list.notice()).hasText("Updated destination for " + code + ".");
        assertThat(list.originalUrlCell(code)).hasText("https://example.com/corrected");
    }

    @Test
    @DisplayName("An empty destination is blocked by the browser and nothing is submitted")
    void emptyDestinationIsBlockedByBrowser() {
        String code = createShortUrl(ORIGINAL);
        EditUrlPage edit = new UrlListPage(page).open().clickEdit(code);

        edit.saveDestination("");

        assertTrue(edit.isDestinationMissingValue());
        assertThat(page).hasURL(BASE_URL + "/urls/" + code + "/edit");
        assertThat(edit.errorAlert()).hasCount(0);
        assertThat(new UrlListPage(page).open().originalUrlCell(code)).hasText(ORIGINAL);
    }

    @Test
    @DisplayName("Cancel returns to the list without changing the destination")
    void cancelDiscardsChanges() {
        String code = createShortUrl(ORIGINAL);
        UrlListPage list = new UrlListPage(page).open();
        EditUrlPage edit = list.clickEdit(code);
        edit.enterDestination("https://example.com/not-saved");

        edit.clickCancel();

        assertThat(page).hasURL(BASE_URL + "/urls");
        assertThat(list.notice()).hasCount(0);
        assertThat(list.originalUrlCell(code)).hasText(ORIGINAL);
    }

    @Test
    @DisplayName("Editing an unknown short code shows a 404 error page")
    void unknownCodeShowsNotFound() {
        Response response = new EditUrlPage(page).openRaw("e2e-does-not-exist");

        assertEquals(404, response.status());
        ErrorPage error = new ErrorPage(page);
        assertThat(error.heading()).isVisible();
        assertThat(error.message()).isVisible();
        assertThat(error.goHomeLink()).isVisible();
    }

    @Test
    @DisplayName("Short code stays the same after an update")
    void shortCodeIsImmutable() {
        String code = createShortUrl(ORIGINAL);
        UrlListPage list = new UrlListPage(page).open();

        list.clickEdit(code).saveDestination("https://example.com/changed");

        assertTrue(list.hasRow(code));
        assertThat(list.editLink(code)).hasAttribute("href", "/urls/" + code + "/edit");
        EditUrlPage reopened = list.clickEdit(code);
        assertThat(reopened.shortCodeInput()).hasValue(code);
    }

    @Test
    @DisplayName("The updated notice is HTML-escaped")
    void updatedNoticeIsHtmlEscaped() {
        UrlListPage list = new UrlListPage(page).openWithUpdatedParam("%3Cb%3Ex%3C%2Fb%3E");

        assertThat(list.notice()).hasText("Updated destination for <b>x</b>.");
    }

    @Test
    @DisplayName("Notice is absent on the plain list page")
    void noNoticeWithoutUpdatedParam() {
        String code = createShortUrl(ORIGINAL);

        UrlListPage list = new UrlListPage(page).open();

        assertTrue(list.hasRow(code));
        assertFalse(list.notice().isVisible());
    }
}
