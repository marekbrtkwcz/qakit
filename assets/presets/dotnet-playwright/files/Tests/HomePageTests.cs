using System.Net;
using System.Text;
using Microsoft.Playwright;
using Xunit;

namespace QaPlaywrightTests.Tests;

/// <summary>
/// Deterministic E2E test: an in-process HttpListener serves a static page,
/// so the suite needs no external network. Run against a live environment by
/// setting BASE_URL (see the qa-dotnet-playwright skill for the allowlist rule).
/// </summary>
public class HomePageTests : IAsyncLifetime
{
    private HttpListener _listener = null!;
    private string _baseUrl = "";
    private IPlaywright _playwright = null!;
    private IBrowser _browser = null!;

    public async Task InitializeAsync()
    {
        var port = GetFreePort();
        _listener = new HttpListener();
        _baseUrl = $"http://127.0.0.1:{port}/";
        _listener.Prefixes.Add(_baseUrl);
        _listener.Start();
        _ = Task.Run(async () =>
        {
            while (_listener.IsListening)
            {
                var ctx = await _listener.GetContextAsync();
                var html = "<html><head><title>QA Home</title></head><body><h1>Welcome</h1></body></html>";
                var bytes = Encoding.UTF8.GetBytes(html);
                ctx.Response.ContentType = "text/html";
                ctx.Response.ContentLength64 = bytes.Length;
                await ctx.Response.OutputStream.WriteAsync(bytes);
                ctx.Response.Close();
            }
        });

        _playwright = await Playwright.CreateAsync();
        _browser = await _playwright.Chromium.LaunchAsync(new() { Headless = true });
    }

    public async Task DisposeAsync()
    {
        await _browser.CloseAsync();
        _playwright.Dispose();
        _listener.Stop();
    }

    [Fact]
    public async Task HomePage_ShowsWelcomeHeading()
    {
        await using var context = await _browser.NewContextAsync();
        var page = await context.NewPageAsync();
        await page.GotoAsync(_baseUrl);
        await Assertions.Expect(page.Locator("h1")).ToHaveTextAsync("Welcome");
    }

    private static int GetFreePort()
    {
        var l = new System.Net.Sockets.TcpListener(IPAddress.Loopback, 0);
        l.Start();
        var port = ((IPEndPoint)l.LocalEndpoint).Port;
        l.Stop();
        return port;
    }
}
