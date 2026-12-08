package io.github.will413028.hawkr.payuni.resolver;

import io.github.will413028.hawkr.payuni.model.MerchantCredential;

public interface MerchantSecretResolver {
    MerchantCredential resolve(String merId);
}
