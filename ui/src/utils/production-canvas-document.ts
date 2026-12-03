const asText = (value: unknown) => value === null || value === undefined ? '' : String(value);
const asRecord = (value: unknown): Record<string, any> => value && typeof value === 'object' && !Array.isArray(value) ? value as Record<string, any> : {};

export type CanvasArtifactRefInput = {
  artifactId: string;
  uri: string;
  sha256?: string;
  mimeType?: string;
};

export function productionCanvasV2Document(input: {
  creative: Record<string, any>;
  shot: Record<string, any>;
  sourceArtifact: CanvasArtifactRefInput;
  resultArtifact: CanvasArtifactRefInput;
  aspect: string;
  rect: {x: number; y: number; width: number; height: number};
  outputWidth: number;
  outputHeight: number;
}) {
  const shotID = asText(input.shot.id);
  const shotTitle = asText(input.shot.title || input.shot.visual || input.shot.shot || shotID);
  const prompt = asText(input.shot.prompt || input.shot.visual);
  const sourceArtifact = input.sourceArtifact;
  const resultArtifact = input.resultArtifact;
  const nodes = [
    {
      id: 'shot', kind: 'domain_ref', title: shotTitle, x: 0, y: 0, width: 280, height: 160,
      domain_ref: {type: 'shot', id: shotID},
      ports: [{id: 'prompt', direction: 'output', data_type: 'text'}],
      metadata: {provider: asText(input.shot.provider), shot_id: shotID, production_group_id: `shot:${shotID}`},
    },
    {
      id: 'generator', kind: 'generator', title: '图片生成', x: 360, y: 0, width: 320, height: 180,
      ports: [
        {id: 'prompt', direction: 'input', data_type: 'text'},
        {id: 'image', direction: 'output', data_type: 'image'},
      ],
      metadata: {capability_id: 'media.image.generate', prompt, shot_id: shotID, production_group_id: `shot:${shotID}`},
    },
    {
      id: 'source-artifact', kind: 'artifact', title: '原始生成结果', x: 760, y: 0, width: 300, height: 180,
      artifact_ref: {
        artifact_id: sourceArtifact.artifactId,
        uri: sourceArtifact.uri,
        sha256: sourceArtifact.sha256 || '',
        mime_type: sourceArtifact.mimeType || 'image/png',
      },
      ports: [{id: 'image', direction: 'input', data_type: 'image'}, {id: 'out', direction: 'output', data_type: 'image'}],
      metadata: {role: 'generated-artifact', shot_id: shotID, production_group_id: `shot:${shotID}`},
    },
    {
      id: 'crop', kind: 'operation', title: `裁切 ${input.aspect}`, x: 1140, y: 0, width: 320, height: 180,
      ports: [{id: 'image', direction: 'input', data_type: 'image'}, {id: 'out', direction: 'output', data_type: 'image'}],
      metadata: {capability_id: 'media.workbench.image.crop', pixel_rect: input.rect, aspect: input.aspect, shot_id: shotID, production_group_id: `shot:${shotID}`},
    },
    {
      id: 'result-artifact', kind: 'artifact', title: '裁切结果', x: 1540, y: 0, width: 300, height: 180,
      artifact_ref: {
        artifact_id: resultArtifact.artifactId,
        uri: resultArtifact.uri,
        sha256: resultArtifact.sha256 || '',
        mime_type: resultArtifact.mimeType || 'image/png',
      },
      ports: [{id: 'image', direction: 'input', data_type: 'image'}],
      metadata: {
        role: 'shot-result',
        output_width: input.outputWidth,
        output_height: input.outputHeight,
        source_artifact_id: sourceArtifact.artifactId,
        shot_id: shotID,
        production_group_id: `shot:${shotID}`,
      },
    },
  ];
  const edges = [
    {id: 'edge-shot-generator', source_node_id: 'shot', source_port_id: 'prompt', target_node_id: 'generator', target_port_id: 'prompt', data_type: 'text', relation: 'informs', metadata: {shot_id: shotID, production_group_id: `shot:${shotID}`}},
    {id: 'edge-generator-source-artifact', source_node_id: 'generator', source_port_id: 'image', target_node_id: 'source-artifact', target_port_id: 'image', data_type: 'image', relation: 'derivation', metadata: {shot_id: shotID, production_group_id: `shot:${shotID}`}},
    {id: 'edge-source-artifact-crop', source_node_id: 'source-artifact', source_port_id: 'out', target_node_id: 'crop', target_port_id: 'image', data_type: 'image', relation: 'derivation', metadata: {shot_id: shotID, production_group_id: `shot:${shotID}`}},
    {id: 'edge-crop-result-artifact', source_node_id: 'crop', source_port_id: 'out', target_node_id: 'result-artifact', target_port_id: 'image', data_type: 'image', relation: 'derivation', metadata: {shot_id: shotID, production_group_id: `shot:${shotID}`}},
  ];
  return {
    schema: 'himind.video.atelier-canvas.v2',
    revision: Number(input.creative.revision) || 0,
    creative_ref: {creative_id: asText(input.creative.id), revision: Number(input.creative.revision) || 1},
    views: [{id: 'production', kind: 'production', label: '单镜生产链', viewport: {x: 0, y: 0, zoom: 0.8}, layout: {mode: 'production-chain'}}],
    default_view: 'production',
    nodes,
    edges,
    metadata: {
      shot_id: shotID,
      production_group_id: `shot:${shotID}`,
      aspect: input.aspect,
      lineage: {
        source_artifact_id: sourceArtifact.artifactId,
        source_sha256: sourceArtifact.sha256 || '',
        result_artifact_id: resultArtifact.artifactId,
        result_sha256: resultArtifact.sha256 || '',
      },
    },
  };
}
