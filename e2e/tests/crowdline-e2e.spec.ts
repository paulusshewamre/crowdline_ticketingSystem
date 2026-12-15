import { expect, Page, test } from '@playwright/test';

const ADMIN_EMAIL = process.env.E2E_ADMIN_EMAIL ?? 'admin@crowdline.et';
const ADMIN_PASSWORD =
  process.env.E2E_ADMIN_PASSWORD ?? 'CrowdlineAdmin#2026!';

const MINIMAL_PDF_BUFFER = Buffer.from(
  '%PDF-1.7\n1 0 obj\n<< /Type /Catalog >>\nendobj\ntrailer\n<< /Root 1 0 R >>\n%%EOF\n',
  'utf-8',
);

function futureDateTimeLocal(daysAhead: number): string {
  const d = new Date(Date.now() + daysAhead * 24 * 60 * 60 * 1000);
  const pad = (n: number) => String(n).padStart(2, '0');
  return `${d.getFullYear()}-${pad(d.getMonth() + 1)}-${pad(d.getDate())}T${pad(d.getHours())}:${pad(d.getMinutes())}`;
}

async function loginThroughUI(
  page: Page,
  email: string,
  password: string,
): Promise<void> {
  await page.goto('/auth/login');
  await page.locator('#login-email').fill(email);
  await page.locator('#login-password').fill(password);
  await page.getByRole('button', { name: 'Sign In' }).click();
}

async function dismissToasts(page: Page): Promise<void> {
  const dismissButtons = page.getByRole('button', {
    name: 'Dismiss notification',
  });
  for (let i = 0; i < 6; i++) {
    if ((await dismissButtons.count()) === 0) {
      return;
    }
    await dismissButtons
      .first()
      .click({ timeout: 1000 })
      .catch(() => undefined);
  }
}

test.describe('Crowdline Full-Stack User Journeys', () => {
  test('enforces route auth guards and completes organizer -> admin -> customer -> check-in -> reports lifecycle', async ({
    browser,
    page,
  }) => {
    const suffix = `${Date.now()}-${Math.floor(Math.random() * 1000)}`;
    const orgEmail = `e2e-org-${suffix}@crowdline.et`;
    const orgPassword = 'OrgPass#2026!';
    const orgName = `Addis Culture Events ${suffix}`;

    const custEmail = `e2e-cust-${suffix}@crowdline.et`;
    const custPassword = 'CustPass#2026!';

    const eventName = `Addis Jazz Night ${suffix}`;

    // 1. Public discovery & unauthenticated route guard redirects
    await page.goto('/');
    await expect(page).toHaveURL(/\/events$/);
    await expect(
      page.getByRole('heading', { name: 'Upcoming Events in Ethiopia' }),
    ).toBeVisible();

    await page.goto('/organizer/dashboard');
    await expect(page).toHaveURL(/\/auth\/login/);

    await page.goto('/admin/dashboard');
    await expect(page).toHaveURL(/\/auth\/login/);

    // 2. Organizer registration & onboarding profile + legal document upload
    const organizerContext = await browser.newContext();
    const orgPage = await organizerContext.newPage();

    await orgPage.goto('/auth/register');
    await orgPage.getByRole('radio', { name: /Event Organizer/i }).click();
    await orgPage.locator('#reg-full-name').fill('Dawit Mekonnen');
    await orgPage.locator('#reg-email').fill(orgEmail);
    await orgPage.locator('#reg-phone').fill('+251911223344');
    await orgPage.locator('#reg-password').fill(orgPassword);
    await orgPage.getByRole('button', { name: 'Create Account' }).click();

    await expect(orgPage).toHaveURL(/\/auth\/login\?registered=1/);
    await orgPage.locator('#login-password').fill(orgPassword);
    await orgPage.getByRole('button', { name: 'Sign In' }).click();

    await expect(orgPage).toHaveURL(/\/organizer\/dashboard$/);

    // Unapproved organizer is blocked from creating events until approved
    await orgPage.goto('/organizer/events/new');
    await expect(orgPage).toHaveURL(/\/organizer\/profile\?approvalRequired=1/);
    await expect(
      orgPage.getByTestId('approval-required-notice'),
    ).toBeVisible();

    await orgPage.locator('#org-name').fill(orgName);
    await orgPage.locator('#org-type').fill('PLC');
    await orgPage.locator('#reg-number').fill(`ET-AA-CR-${suffix}`);
    await orgPage.locator('#contact-email').fill(`contact-${suffix}@crowdline.et`);
    await orgPage.locator('#contact-phone').fill('+251911556677');
    await orgPage
      .locator('#business-address')
      .fill('Bole Sub-City, Addis Ababa');
    await orgPage.getByTestId('submit-profile-btn').click();

    await expect(orgPage.getByTestId('profile-status-badge')).toHaveText(
      'PENDING',
    );

    await orgPage.locator('#file-upload').setInputFiles({
      name: 'commercial-license.pdf',
      mimeType: 'application/pdf',
      buffer: MINIMAL_PDF_BUFFER,
    });
    await expect(
      orgPage.getByTestId('uploaded-documents-list'),
    ).toContainText('commercial-license.pdf');

    // 3. Admin approves Organizer & sets ORGANIZER commission rule (8.00%)
    const adminContext = await browser.newContext();
    const adminPage = await adminContext.newPage();

    await loginThroughUI(adminPage, ADMIN_EMAIL, ADMIN_PASSWORD);
    await expect(adminPage).toHaveURL(/\/admin\/dashboard$/);

    await adminPage.goto('/admin/organizers');
    await adminPage.getByTestId('status-tab-PENDING').click();
    await adminPage.locator('#organizer-search').fill(orgName);
    await adminPage.getByTestId('search-submit-btn').click();

    const orgRow = adminPage.locator('tr', { hasText: orgName });
    await expect(orgRow).toBeVisible();
    await orgRow.getByRole('link', { name: 'Review' }).click();

    await expect(
      adminPage.getByTestId('admin-review-documents-list'),
    ).toContainText('commercial-license.pdf');
    await adminPage.getByTestId('open-approve-modal-btn').click();
    await adminPage.locator('#approve-comments').fill('Verified license.');
    await adminPage.getByTestId('confirm-approve-btn').click();
    await expect(adminPage.getByTestId('review-status-badge')).toHaveText(
      'APPROVED',
    );

    await adminPage.goto('/admin/commissions');
    await adminPage.locator('#comm-scope').selectOption('ORGANIZER');
    const orgOption = adminPage
      .locator('#comm-organizer option', { hasText: orgName })
      .first();
    await expect(orgOption).toBeAttached();
    const orgOptionVal = await orgOption.getAttribute('value');
    expect(orgOptionVal).toBeTruthy();
    await adminPage.locator('#comm-organizer').selectOption(orgOptionVal!);
    await adminPage.locator('#comm-rate').fill('8.00');
    await adminPage.getByRole('button', { name: 'Save Active Rule' }).click();
    await expect(adminPage.locator('table')).toContainText(orgName);
    await expect(adminPage.locator('table')).toContainText('8.00%');

    // 4. Approved Organizer creates event, adds VIP category, uploads permit & submits
    await orgPage.goto('/organizer/events/new');
    await expect(orgPage).toHaveURL(/\/organizer\/events\/new$/);

    await orgPage.locator('#ev-name').fill(eventName);
    await orgPage.locator('#ev-category').selectOption('CONCERT');
    await orgPage.locator('#ev-start-date').fill(futureDateTimeLocal(10));
    await orgPage.locator('#ev-location').fill('Millennium Hall, Addis Ababa');
    await orgPage.locator('#ev-capacity').fill('100');
    await orgPage
      .locator('#ev-description')
      .fill('Live Ethiopian jazz showcase with full acoustic stage.');
    await orgPage.getByTestId('save-event-details-btn').click();

    await expect(orgPage).toHaveURL(/\/organizer\/events\/[^/]+\/edit$/);

    await orgPage.getByTestId('builder-tab-categories').click();
    await orgPage.locator('#cat-name').fill('VIP');
    await orgPage.locator('#cat-price').fill('1000');
    await orgPage.locator('#cat-qty').fill('25');
    await orgPage
      .locator('#cat-desc')
      .fill('Front row seating with complimentary refreshments');
    await orgPage.getByTestId('add-ticket-category-btn').click();
    await expect(orgPage.locator('table')).toContainText('VIP');
    await expect(orgPage.locator('table')).toContainText('ETB');

    await orgPage.getByTestId('builder-tab-documents').click();
    await orgPage.getByTestId('event-doc-file-input').setInputFiles({
      name: 'venue-permit.pdf',
      mimeType: 'application/pdf',
      buffer: MINIMAL_PDF_BUFFER,
    });
    await expect(orgPage.locator('table')).toContainText('venue-permit.pdf');

    await dismissToasts(orgPage);
    await orgPage.getByTestId('submit-event-review-btn').click();
    await expect(
      orgPage.getByTestId('pending-review-lock-banner'),
    ).toBeVisible();

    // 5. Admin approves event for public discovery & sales
    await adminPage.goto('/admin/events');
    await adminPage.getByTestId('admin-events-tab-PENDING_REVIEW').click();
    const eventRow = adminPage.locator('tr', { hasText: eventName });
    await expect(eventRow).toBeVisible();
    await eventRow.getByRole('link', { name: /Inspect & Review/i }).click();

    await adminPage.getByTestId('open-approve-event-modal-btn').click();
    await adminPage.getByTestId('confirm-moderation-modal-btn').click();
    await expect(
      adminPage.getByTestId('open-suspend-event-modal-btn'),
    ).toBeVisible();

    // 6. Customer registers, discovers event, reserves 2 VIP tickets, pays via SkyPay sandbox
    const customerContext = await browser.newContext();
    const custPage = await customerContext.newPage();

    await custPage.goto('/auth/register');
    await custPage.getByRole('radio', { name: /Customer/i }).click();
    await custPage.locator('#reg-full-name').fill('Selamawit Tadesse');
    await custPage.locator('#reg-email').fill(custEmail);
    await custPage.locator('#reg-password').fill(custPassword);
    await custPage.getByRole('button', { name: 'Create Account' }).click();

    await expect(custPage).toHaveURL(/\/auth\/login\?registered=1/);
    await custPage.locator('#login-password').fill(custPassword);
    await custPage.getByRole('button', { name: 'Sign In' }).click();
    await expect(custPage).toHaveURL(/\/events$/);

    await custPage.locator('#events-search-q').fill(eventName);
    await custPage.getByTestId('events-apply-filters-btn').click();
    await custPage.getByRole('link', { name: eventName }).first().click();

    await expect(custPage).toHaveURL(/\/events\/[^/]+$/);
    await custPage.locator('[data-testid^="increment-cat-"]').first().click();
    await custPage.locator('[data-testid^="increment-cat-"]').first().click();
    await expect(custPage.getByTestId('selected-total-amount')).toContainText(
      '2,000.00',
    );
    await custPage.getByTestId('reserve-tickets-btn').click();

    await expect(custPage).toHaveURL(/\/customer\/checkout\/[^/]+$/);
    await expect(custPage.getByTestId('countdown-banner')).toBeVisible();
    await expect(custPage.getByTestId('countdown-display')).toBeVisible();

    await custPage.getByTestId('pay-with-skypay-btn').click();
    await expect(custPage.getByTestId('skypay-pending-panel')).toBeVisible();

    await custPage.getByTestId('mock-pay-success-btn').click();
    await expect(
      custPage.getByTestId('payment-confirmed-panel'),
    ).toBeVisible();

    // 7. Customer opens electronic QR pass & downloads PDF
    await custPage.getByTestId('view-my-tickets-link').click();
    await expect(custPage).toHaveURL(/\/customer\/tickets$/);
    await expect(custPage.getByTestId('ticket-card')).toHaveCount(2);

    await custPage.getByTestId('view-qr-pass-link').first().click();
    await expect(custPage).toHaveURL(/\/customer\/tickets\/[^/]+$/);
    await expect(custPage.getByTestId('ticket-qr-image')).toHaveAttribute(
      'src',
      /^data:image\/png;base64,/,
    );
    const ticketNumber = (
      await custPage.getByTestId('ticket-number-display').innerText()
    ).trim();
    expect(ticketNumber).toMatch(/^TKT-/);

    const [pdfDownload] = await Promise.all([
      custPage.waitForEvent('download'),
      custPage.getByTestId('pass-download-pdf-btn').click(),
    ]);
    expect(pdfDownload.suggestedFilename()).toContain(ticketNumber);

    // 8. Organizer checks in ticket at entrance & verifies duplicate check-in rejection
    await orgPage.goto('/organizer/verify-tickets');
    await orgPage.getByTestId('verify-event-select').selectOption(
      await orgPage
        .locator('#checkin-event-select option', { hasText: eventName })
        .first()
        .getAttribute('value') ?? '',
    );
    await orgPage.getByTestId('verify-code-input').fill(ticketNumber);
    await orgPage.getByTestId('verify-submit-btn').click();

    await expect(orgPage.getByTestId('verify-success-banner')).toContainText(
      'VALID — ADMITTED',
    );

    await orgPage.getByTestId('scan-next-btn').click();
    await orgPage.getByTestId('verify-code-input').fill(ticketNumber);
    await orgPage.getByTestId('verify-submit-btn').click();
    await expect(orgPage.getByTestId('verify-error-banner')).toContainText(
      'ALREADY USED — DENY ENTRY',
    );

    // 9. Dashboards, role-isolated reports, PDF/XLSX export & audit logs
    await orgPage.goto('/organizer/dashboard');
    await expect(orgPage.getByRole('main')).toContainText('2,000.00');
    await expect(orgPage.getByRole('main')).toContainText('160.00');
    await expect(orgPage.getByRole('main')).toContainText('1,840.00');

    await orgPage.goto('/organizer/reports');
    await expect(orgPage.getByRole('tab', { name: 'Organizers' })).toHaveCount(
      0,
    );
    await expect(orgPage.getByRole('tab', { name: 'Events' })).toBeVisible();

    await adminPage.goto('/admin/reports');
    await expect(
      adminPage.getByRole('tab', { name: 'Organizers' }),
    ).toBeVisible();
    await adminPage.getByRole('tab', { name: 'Transactions' }).click();
    await expect(adminPage.locator('table')).toContainText(eventName);

    const [xlsxDownload] = await Promise.all([
      adminPage.waitForEvent('download'),
      adminPage.getByRole('button', { name: /Export Excel/i }).click(),
    ]);
    expect(xlsxDownload.suggestedFilename()).toMatch(/\.xlsx$/);

    await adminPage.goto('/admin/audit-logs');
    await expect(adminPage.locator('table')).toBeVisible();

    await organizerContext.close();
    await adminContext.close();
    await customerContext.close();
  });
});
