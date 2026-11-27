# Projects: rules that protect the plan's website allowance

- **One project is one website.** A plan allows a number of active websites
  (`plans.Definition.Sites`). Creating or restoring a project past it is
  refused (`LIMIT_REACHED`), one at a time per organization.
- **A project's domain stays that website.** Editing may move it between
  hosts of the same registrable domain (`www.`, a subdomain;
  `platform/websites.SameSite`) but never to another site or back to none.
  Why: otherwise three projects could serve any number of websites.
- **Only admins edit a project.**
- **The Default placeholder** (named "Default", no domain) holds no
  allowance. Giving it a website counts against the limit.
- **A new website takes over the placeholder only when it is empty.** If the
  placeholder already holds work (an AI tracker, rank tracking, an audit,
  drafts, saved keywords, a local watch, a publishing or Google connection),
  the new website gets its own project. Why: on 27 Nov 2026 a new "Uplumo"
  project took over a placeholder holding another business's AI checks and
  Search Console data, which then showed under uplumo.com.
- **Tools follow the project's website.** Rank tracking and the AI visibility
  tracker refuse a domain that is not the project's site; competitors are
  free to choose.
