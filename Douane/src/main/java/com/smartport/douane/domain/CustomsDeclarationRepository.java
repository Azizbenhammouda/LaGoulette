package com.smartport.douane.domain;

import org.springframework.data.jpa.repository.JpaRepository;

import java.util.List;

public interface CustomsDeclarationRepository extends JpaRepository<CustomsDeclaration, String> {
    List<CustomsDeclaration> findByVesselImoOrderBySubmittedAtDesc(String vesselImo);
}
