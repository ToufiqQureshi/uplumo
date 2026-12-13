# How fix-it works for a user

1. Open a website in Uplumo and choose **Fix it**.
2. Choose the platform:
   - **Webflow:** Site settings > Apps & integrations > API access >
     Generate API token, with read and write access to **Pages** and
     **Sites**. Paste the token, pick the website, connect.
   - **Wix:** click **Install on Wix**, pick the site in Wix and allow
     access. Wix sends you back to Uplumo, connected.
   - **Shopify:** type the store address (`your-store.myshopify.com`), click
     **Install on Shopify** and approve. Shopify sends you back, connected.
   - Until Uplumo's Wix or Shopify app passes that platform's review, its
     button says **soon** and the card explains it is coming soon. Staff
     see the same **soon** label but keep the install button, to test it.
3. Uplumo lists the website's pages (Shopify: pages and products), those
   with a title or description problem first (missing, too long, too short,
   by the site audit's ranges).
4. Write a better title or description and click **Save**.
   - Webflow: saved in the designer; click **Publish site** to make it live.
     This publishes everything waiting in Webflow, including design changes.
   - Wix: that page's tags go live at once.
   - Shopify: live at once.
5. Every change is listed with the old text. **Undo** puts the old text back,
   unless someone changed it on the website since then.
6. Webflow CMS template pages take their title from each item and cannot be
   changed here. Wix lists static pages only.
