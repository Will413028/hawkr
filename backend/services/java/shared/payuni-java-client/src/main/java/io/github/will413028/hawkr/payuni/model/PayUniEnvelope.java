package io.github.will413028.hawkr.payuni.model;

public record PayUniEnvelope(String merId, String version, String encryptInfo, String hashInfo) {
}
