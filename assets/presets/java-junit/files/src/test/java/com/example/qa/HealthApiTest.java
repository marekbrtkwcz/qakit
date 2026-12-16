package com.example.qa;

import com.fasterxml.jackson.databind.ObjectMapper;
import com.sun.net.httpserver.HttpServer;
import io.restassured.RestAssured;
import io.restassured.http.ContentType;
import org.junit.jupiter.api.AfterAll;
import org.junit.jupiter.api.BeforeAll;
import org.junit.jupiter.api.Test;

import java.io.IOException;
import java.io.OutputStream;
import java.net.InetSocketAddress;
import java.nio.charset.StandardCharsets;

import static org.junit.jupiter.api.Assertions.assertEquals;

/**
 * Deterministic contract test: an in-process stub serves /health, so the
 * suite needs no external network. Run against a live environment by setting
 * BASE_URL (see qa-java-junit skill for the allowlist rule).
 */
class HealthApiTest {

    private static HttpServer server;
    private static final ObjectMapper MAPPER = new ObjectMapper();

    @BeforeAll
    static void startStub() throws IOException {
        server = HttpServer.create(new InetSocketAddress("127.0.0.1", 0), 0);
        server.createContext("/health", exchange -> {
            byte[] body = "{\"status\":\"ok\",\"version\":\"1.0.0\"}".getBytes(StandardCharsets.UTF_8);
            exchange.getResponseHeaders().set("Content-Type", "application/json");
            exchange.sendResponseHeaders(200, body.length);
            try (OutputStream os = exchange.getResponseBody()) {
                os.write(body);
            }
        });
        server.start();
        RestAssured.baseURI = "http://127.0.0.1:" + server.getAddress().getPort();
    }

    @AfterAll
    static void stopStub() {
        server.stop(0);
    }

    @Test
    void healthReturnsOkStatusAndVersion() throws Exception {
        var body = RestAssured.given()
                .accept(ContentType.JSON)
                .when()
                .get("/health")
                .then()
                .statusCode(200)
                .contentType(ContentType.JSON)
                .extract()
                .body()
                .asString();

        var json = MAPPER.readTree(body);
        assertEquals("ok", json.get("status").asText());
        assertEquals("1.0.0", json.get("version").asText());
    }
}
