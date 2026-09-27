package br.edu.utfpr.bussola_api;

import org.junit.jupiter.api.Test;
import org.springframework.modulith.core.ApplicationModules;

class ModulithStructureTest {

    @Test
    void verifiesModularStructure() {
        ApplicationModules.of(BussolaApiApplication.class).verify();
    }
}
