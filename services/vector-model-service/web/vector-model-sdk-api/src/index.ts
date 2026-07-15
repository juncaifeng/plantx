import { KitApiClient, createClient, type KitClientOptions } from '@plantx/kit-sdk-api';

export type ProviderType =
  | 'PROVIDER_TYPE_UNSPECIFIED'
  | 'PROVIDER_TYPE_OPENAI_COMPATIBLE';

export interface VectorModel {
  id: string;
  tenant_id: string;
  name: string;
  model_id: string;
  provider_type: ProviderType;
  endpoint: string;
  dimensions: number;
  labels: Record<string, string>;
  created_at?: string;
  updated_at?: string;
}

export interface CreateModelRequest {
  name: string;
  model_id: string;
  provider_type: ProviderType;
  endpoint?: string;
  dimensions?: number;
  labels?: Record<string, string>;
  api_key_env?: string;
}

export interface ListModelsRequest {
  page_size?: number;
  page_token?: string;
}

export interface ListModelsResponse {
  models: VectorModel[];
  next_page_token: string;
  total: number;
}

export interface UpdateModelRequest {
  id: string;
  name?: string;
  model_id?: string;
  provider_type?: ProviderType;
  endpoint?: string;
  dimensions?: number;
  labels?: Record<string, string>;
  api_key_env?: string;
}

export interface EmbedRequest {
  model_id: string;
  inputs: string[];
}

export interface EmbeddingVector {
  values: number[];
  dimensions: number;
}

export interface EmbedResponse {
  model_id: string;
  embeddings: EmbeddingVector[];
  dimensions: number;
  provider_model_id: string;
}

export class VectorModelClient {
  constructor(private client: KitApiClient) {}

  createModel(req: CreateModelRequest) {
    return this.client.post<VectorModel>('/vector-model/v1/models', req);
  }

  getModel(id: string) {
    return this.client.get<VectorModel>(`/vector-model/v1/models/${id}`);
  }

  listModels(req: ListModelsRequest = {}) {
    const params = new URLSearchParams();
    if (req.page_size) params.set('page_size', String(req.page_size));
    if (req.page_token) params.set('page_token', req.page_token);
    const qs = params.toString();
    return this.client.get<ListModelsResponse>(`/vector-model/v1/models${qs ? '?' + qs : ''}`);
  }

  updateModel(req: UpdateModelRequest) {
    const { id, ...body } = req;
    return this.client.put<VectorModel>(`/vector-model/v1/models/${id}`, body);
  }

  deleteModel(id: string) {
    return this.client.delete<{ success: boolean }>(`/vector-model/v1/models/${id}`);
  }

  embed(req: EmbedRequest) {
    return this.client.post<EmbedResponse>('/vector-model/v1/embed', req);
  }
}

export function createVectorModelClient(options: KitClientOptions): VectorModelClient {
  return new VectorModelClient(createClient(options));
}
