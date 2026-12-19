# Analytics: how it works for a user

1. Open Traffic. With no visits yet, copy the tracking code and paste it in
   the site's `<head>`. Open the site once; visits show within a minute.
2. If the page says tracking is half working, the site runs an old code:
   replace it. Until then no numbers are shown, because they would be wrong.
3. Under "What counts as a lead?", tick the actions that mean business for
   you (a booking button, a form, a download). Missing one? Add
   `data-uplumo-event="Name"` to the button, or call `uplumo("Name")`.
4. The top of the page shows Visitors, Visits, Sent by AI and Leads (or a
   "Choose lead actions" button until leads are picked), each against the
   previous period with the old number ("+25% (was 40)"; no comparison when
   the previous period has no data), then one sentence from the data: the
   best lead source, or else where most visits came from and the page that
   brought in the most. A chart of daily visitors follows.
5. The rest is one page, in the order an owner asks:
   - **Where they came from:** sources (with leads once picked), visitors
     from AI assistants and where they landed, websites that sent visitors,
     UTM campaigns.
   - **Why they came:** the pages that brought them in, and countries.
   - **What they did:** pages they read, actions they took (form, call,
     email, WhatsApp, downloads, tagged buttons), busy pages and their leads.
   - **Where they went:** links and contact buttons they clicked, the last
     page before leaving, devices.
   A list with nothing in it is not shown. "What counts as a lead?" is last.
