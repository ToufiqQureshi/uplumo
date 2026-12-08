# How fix-it works for a user

1. Open a website in Uplumo and choose **Fix it**.
2. Choose Webflow. In Webflow: Site settings > Apps & integrations > API
   access > Generate API token, with read and write access to **Pages** and
   **Sites**. Paste the token, pick the website, connect.
3. Uplumo lists the website's pages, those with a title or description
   problem first (missing, too long, too short, by the site audit's ranges).
4. Write a better title or description and click **Save to Webflow**. The
   change is saved in Webflow's designer, not yet live.
5. Click **Publish site** to make it live. This publishes everything waiting
   in Webflow, including design changes made there.
6. Every change is listed with the old text. **Undo** puts the old text back,
   unless someone changed it in Webflow since then.
7. CMS template pages take their title from each item and cannot be changed here.
