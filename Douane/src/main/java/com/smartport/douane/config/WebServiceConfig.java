package com.smartport.douane.config;

import com.smartport.douane.soap.DouaneNamespace;
import com.smartport.douane.soap.SoapMessages;
import jakarta.xml.bind.JAXBException;
import org.springframework.boot.web.servlet.ServletRegistrationBean;
import org.springframework.context.ApplicationContext;
import org.springframework.context.annotation.Bean;
import org.springframework.context.annotation.Configuration;
import org.springframework.core.io.ClassPathResource;
import org.springframework.oxm.jaxb.Jaxb2Marshaller;
import org.springframework.ws.config.annotation.EnableWs;
import org.springframework.ws.config.annotation.WsConfigurer;
import org.springframework.ws.server.EndpointInterceptor;
import org.springframework.ws.soap.server.endpoint.interceptor.PayloadValidatingInterceptor;
import org.springframework.ws.transport.http.MessageDispatcherServlet;
import org.springframework.ws.wsdl.wsdl11.DefaultWsdl11Definition;
import org.springframework.xml.xsd.SimpleXsdSchema;
import org.springframework.xml.xsd.XsdSchema;

import java.util.List;

@EnableWs
@Configuration
public class WebServiceConfig implements WsConfigurer {
    @Bean(name = "messageDispatcherServlet")
    public ServletRegistrationBean<MessageDispatcherServlet> messageDispatcherServlet(
            ApplicationContext applicationContext) {
        MessageDispatcherServlet servlet = new MessageDispatcherServlet();
        servlet.setApplicationContext(applicationContext);
        servlet.setTransformWsdlLocations(true);
        return new ServletRegistrationBean<>(servlet, "/ws/*");
    }

    @Bean(name = "douane")
    public DefaultWsdl11Definition defaultWsdl11Definition(XsdSchema douaneSchema) {
        DefaultWsdl11Definition definition = new DefaultWsdl11Definition();
        definition.setPortTypeName("DouanePort");
        definition.setLocationUri("/ws");
        definition.setTargetNamespace(DouaneNamespace.URI);
        definition.setSchema(douaneSchema);
        return definition;
    }

    @Bean
    public XsdSchema douaneSchema() {
        return new SimpleXsdSchema(new ClassPathResource("xsd/douane.xsd"));
    }

    @Bean
    public PayloadValidatingInterceptor payloadValidatingInterceptor(XsdSchema douaneSchema) {
        PayloadValidatingInterceptor interceptor = new PayloadValidatingInterceptor();
        interceptor.setXsdSchema(douaneSchema);
        interceptor.setValidateRequest(true);
        interceptor.setValidateResponse(true);
        return interceptor;
    }

    @Override
    public void addInterceptors(List<EndpointInterceptor> interceptors) {
        interceptors.add(payloadValidatingInterceptor(douaneSchema()));
    }

    @Bean
    public Jaxb2Marshaller jaxb2Marshaller() throws JAXBException {
        Jaxb2Marshaller marshaller = new Jaxb2Marshaller();
        marshaller.setClassesToBeBound(
                SoapMessages.RegisterVesselRequest.class,
                SoapMessages.RegisterVesselResponse.class,
                SoapMessages.SubmitCustomsDeclarationRequest.class,
                SoapMessages.SubmitCustomsDeclarationResponse.class,
                SoapMessages.VerifyCustomsDeclarationRequest.class,
                SoapMessages.VerifyCustomsDeclarationResponse.class,
                SoapMessages.ValidateCargoClearanceRequest.class,
                SoapMessages.ValidateCargoClearanceResponse.class,
                SoapMessages.GetVesselHistoryRequest.class,
                SoapMessages.GetVesselHistoryResponse.class,
                SoapMessages.VesselRecord.class,
                SoapMessages.DeclarationRecord.class);
        return marshaller;
    }
}
