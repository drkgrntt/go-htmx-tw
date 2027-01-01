package controllers

import "github.com/gofiber/fiber/v2"

// NoContentEncoding refuses any request that says its body is encoded. Mount it
// before anything that can read a body.
//
// Fiber's BodyParser, and fasthttp's multipart reader behind FormValue,
// decompress such a body with no size limit, so BodyLimit does not bound them: a
// few kilobytes can take all of the server's memory. Browsers and Mailgun send
// requests uncompressed.
func NoContentEncoding(c *fiber.Ctx) error {
	if len(c.Request().Header.PeekAll(fiber.HeaderContentEncoding)) > 0 {
		return c.SendStatus(fiber.StatusUnsupportedMediaType)
	}
	return c.Next()
}
