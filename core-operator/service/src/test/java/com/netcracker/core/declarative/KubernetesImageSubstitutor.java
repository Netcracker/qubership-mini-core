package com.netcracker.core.declarative;

import java.util.Set;

import org.testcontainers.utility.DockerImageName;
import org.testcontainers.utility.ImageNameSubstitutor;
import org.testcontainers.utility.TestcontainersConfiguration;

public class KubernetesImageSubstitutor extends ImageNameSubstitutor {

    private static final Set<String> MIRRORED_REPOSITORIES = Set.of("etcd", "kube-apiserver");

    private final String mirrorRegistry = TestcontainersConfiguration.getInstance()
            .getEnvVarOrProperty("kubernetes.image.registry", "");

    @Override
    public DockerImageName apply(DockerImageName original) {
        if (mirrorRegistry.isBlank() || !"registry.k8s.io".equals(original.getRegistry())
                || !MIRRORED_REPOSITORIES.contains(original.getRepository())) {
            return original;
        }
        return original.withRegistry(mirrorRegistry).asCompatibleSubstituteFor(original);
    }

    @Override
    protected String getDescription() {
        return "Core Operator Kubernetes image mirror";
    }
}
