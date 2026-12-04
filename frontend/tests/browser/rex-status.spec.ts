import { expect, test } from '@playwright/test';
import { connectFedora } from '../support/journey-relay';

test('names Rex on the phone when its inventory is unavailable', async ({ page }) => {
  await connectFedora(page, {
    herdr_status: { product: 'rex', server_version: '0.1.0-preview.25' },
    inventory: { state: 'error' },
  });
  await expect(page.getByText('Fedora is connected, but its Rex agent inventory is unavailable.')).toBeVisible();
  await page.getByRole('button', { name: 'Settings' }).click();
  const card = page.locator('.relay-row').filter({ hasText: 'Fedora' });
  await expect(card.getByText('Rex server: 0.1.0-preview.25')).toBeVisible();
  await expect(card.getByText('Rex agent inventory unavailable.')).toBeVisible();
  await expect(card).not.toContainText('Herdr');
});
