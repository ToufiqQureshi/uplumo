package audit

// issueSnippets holds a generic, correct code or config example for the issue
// types where one exists. They are shown only in the developer report, as a
// starting point to adapt: example.com is a placeholder, and none assumes a
// framework. Issue types without an entry have no honest generic example.
var issueSnippets = map[IssueType]string{
	IssueInvalidHTMLLanguage: `<html lang="en">`,
	IssueMissingViewport:     `<meta name="viewport" content="width=device-width, initial-scale=1">`,
	IssueMultipleTitles:      "<head>\n  <title>Page topic | Brand</title>\n</head>",
	IssueMultipleDescriptions: "<head>\n" +
		"  <meta name=\"description\" content=\"One short summary of this page, about 70 to 160 characters.\">\n</head>",
	IssueMultipleCanonicals: "<head>\n  <link rel=\"canonical\" href=\"https://www.example.com/page/\">\n</head>",
	IssueRelativeCanonical:  `<link rel="canonical" href="https://www.example.com/page/">`,
	IssueBadCanonicalTarget: `<link rel="canonical" href="https://www.example.com/final-live-page/">`,
	IssueHTTPLinks:          `<a href="https://www.example.com/page/">Page</a>`,
	IssueInsecureForm:       `<form action="https://www.example.com/subscribe" method="post">`,
	IssueImagesMissingSize: "<img src=\"/images/hero.jpg\" alt=\"Describe the image\" width=\"1200\" height=\"630\">\n\n" +
		"/* Keep the image responsive; the width and height attributes still reserve the space. */\n" +
		"img { max-width: 100%; height: auto; }",
	IssueLargeImage: "<img\n  src=\"/images/photo-800.webp\"\n" +
		"  srcset=\"/images/photo-400.webp 400w, /images/photo-800.webp 800w, /images/photo-1600.webp 1600w\"\n" +
		"  sizes=\"(max-width: 800px) 100vw, 800px\"\n" +
		"  width=\"800\" height=\"600\" alt=\"Describe the image\"\n" +
		"  loading=\"lazy\" decoding=\"async\">\n\n" +
		"<!-- Remove loading=\"lazy\" for the main image visible at the top of the page. -->",
	IssueMissingHSTS: "# Send this header on every HTTPS response.\n" +
		"# Test with a short max-age (for example 300) first, then raise it to a year.\n" +
		"Strict-Transport-Security: max-age=31536000\n\n" +
		"# nginx (inside the server block that serves HTTPS):\n" +
		"add_header Strict-Transport-Security \"max-age=31536000\" always;\n\n" +
		"# Apache (needs mod_headers):\n" +
		"Header always set Strict-Transport-Security \"max-age=31536000\"",
	IssueRedirectChain: "# Redirect the old URL straight to the final URL in one step.\n\n" +
		"# nginx:\nlocation = /old-page { return 301 https://www.example.com/final-page/; }\n\n" +
		"# Apache:\nRedirect 301 /old-page https://www.example.com/final-page/",
	IssueBrokenPage: "# The page is gone for good: redirect it to the closest live page.\n\n" +
		"# nginx:\nlocation = /removed-page { return 301 https://www.example.com/closest-page/; }\n\n" +
		"# Apache:\nRedirect 301 /removed-page https://www.example.com/closest-page/",
	IssueHostNotRedirected: "# Send the other address to the main one, keeping the path.\n\n" +
		"# nginx (a server block for the other host):\nserver {\n  server_name www.example.com;\n  return 301 https://example.com$request_uri;\n}\n\n" +
		"# Apache (.htaccess, needs mod_rewrite):\nRewriteEngine On\nRewriteCond %{HTTP_HOST} ^www\\.example\\.com$ [NC]\nRewriteRule ^ https://example.com%{REQUEST_URI} [R=301,L]",
	IssueHTTPNotRedirected: "# Send every http:// request to https://, keeping the path.\n\n" +
		"# nginx:\nserver {\n  listen 80;\n  server_name example.com;\n  return 301 https://example.com$request_uri;\n}\n\n" +
		"# Apache (.htaccess, needs mod_rewrite):\nRewriteEngine On\nRewriteCond %{HTTPS} off\nRewriteRule ^ https://%{HTTP_HOST}%{REQUEST_URI} [R=301,L]",
	IssueMissingCanonical: "<head>\n  <link rel=\"canonical\" href=\"https://example.com/this-page/\">\n</head>",
	IssueHeadingOrderSkip: "<h1>Page title</h1>\n  <h2>Section</h2>\n    <h3>Sub-section</h3>\n  <h2>Next section</h2>",
}
